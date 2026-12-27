package delivery

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
)

// The source GET and destination PATCH have independent lifetimes. A slow
// upload can outlive the source stream even when every PATCH succeeds.
type cnbSource struct {
	ctx        context.Context
	body       io.ReadCloser
	reopen     func() (io.ReadCloser, error)
	size, read int64
	tempPath   string
}

func (s *cnbSource) close() {
	s.body.Close()
	if s.tempPath != "" {
		os.Remove(s.tempPath)
	}
}

// GetBody opens a new verified stream of the same digest. Reopen at most
// once, replaying the prefix locally, including any bytes buffered but not
// yet sent. Neither the upload session nor its acknowledged offset moves.
func (s *cnbSource) resume() error {
	s.body.Close()
	s.body = http.NoBody
	fresh, err := s.reopen()
	s.reopen = nil
	if err != nil {
		return err
	}
	s.body = fresh
	_, err = io.CopyN(io.Discard, fresh, s.read)
	return err
}

func (s *cnbSource) Read(p []byte) (int, error) {
	if err := s.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := s.body.Read(p)
	s.read += int64(n)
	// In particular, never hide a verification error after the last byte.
	if err == nil || s.read >= s.size || s.reopen == nil || errors.Is(err, context.Canceled) || s.ctx.Err() != nil {
		return n, err
	}
	return n, s.resume()
}

// Drain and verify large compressed blobs before the first PATCH. Bound the
// scratch space to 1 GiB per in-flight layer. Smaller and very large layers,
// and runners without writable temp storage, retain streaming and recovery.
func (s *cnbSource) prepare() error {
	if s.size < 64<<20 || s.size > 1<<30 {
		return nil
	}
	file, err := os.CreateTemp("", "lazycat-cnb-*")
	if err != nil {
		return nil
	}
	// Linux runners can unlink the private file immediately, even if the
	// process is killed. Otherwise remove it after closing the handle.
	if os.Remove(file.Name()) != nil {
		s.tempPath = file.Name()
	}
	n, err := io.Copy(file, io.LimitReader(s, s.size+1))
	if err != nil || n != s.size {
		file.Close()
		var pathErr *os.PathError
		if errors.As(err, &pathErr) && pathErr.Op == "write" {
			if s.reopen == nil || s.ctx.Err() != nil {
				return &cnbError{detail: "CNB temporary layer write failed; check free disk space", cause: err}
			}
			// No PATCH yet: on a full scratch disk stream from byte zero.
			s.read = 0
			if err := s.resume(); err != nil {
				return cnbFailure("CNB source layer reopen failed", err)
			}
			return nil
		}
		if err == nil {
			err = io.ErrUnexpectedEOF
		}
		return cnbFailure(fmt.Sprintf("CNB source layer read failed at byte %d of %d", n, s.size), err)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		file.Close()
		return &cnbError{detail: "CNB temporary layer rewind failed", cause: err}
	}
	s.body.Close()
	s.body = file
	s.reopen = nil
	s.read = 0
	return nil
}
