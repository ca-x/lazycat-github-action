package delivery

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"testing"
	"testing/iotest"
)

// A live upstream may close an idle download while the destination accepts
// earlier chunks. Model an upstream that must be drained before the first PATCH.
type shortLivedSource struct {
	remaining int64
	uploading bool
	closed    bool
}

func (s *shortLivedSource) Read(p []byte) (int, error) {
	if s.uploading {
		return 0, errors.New("upstream stream expired")
	}
	if s.remaining == 0 {
		return 0, io.EOF
	}
	n := min(int64(len(p)), s.remaining)
	clear(p[:n])
	s.remaining -= n
	return int(n), nil
}

func (s *shortLivedSource) Close() error { s.closed = true; return nil }

func TestCNBSpoolsLargeSourceBeforeUploading(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	const size = 64<<20 + 42
	body := &shortLivedSource{remaining: size}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPatch, "https://registry.example/upload", body)
	if err != nil {
		t.Fatal(err)
	}
	req.ContentLength = size
	var sent int64
	base := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		defer r.Body.Close()
		body.uploading = true
		if !body.closed || body.remaining != 0 {
			t.Error("source was still open during upload")
		}
		n, err := io.Copy(io.Discard, r.Body)
		if err != nil || n != r.ContentLength {
			t.Fatalf("bytes=%d err=%v", n, err)
		}
		sent += n
		return uploadResponse(r, 202, "/next", fmt.Sprintf("0-%d", sent-1)), nil
	})
	resp, err := newCNBUploadTransport(base, req.URL.Host).RoundTrip(req)
	if err != nil || sent != size {
		t.Fatalf("sent=%d err=%v", sent, err)
	}
	resp.Body.Close()
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatalf("left temporary files: %v %v", files, err)
	}
}

func TestCNBInterruptedSourceKeepsDestinationCursor(t *testing.T) {
	data := make([]byte, cnbChunkSize+2222)
	for i := range data {
		data[i] = byte(i % 251)
	}
	req := uploadRequest(t, t.Context(), data)
	open := req.GetBody
	var reopened, patches int
	req.GetBody = func() (io.ReadCloser, error) { reopened++; return open() }
	req.Body = io.NopCloser(io.MultiReader(bytes.NewReader(data[:cnbChunkSize+100]), iotest.ErrReader(errors.New("source stream interrupted"))))
	var sent int
	base := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		defer r.Body.Close()
		patches++
		b, err := io.ReadAll(r.Body)
		if err != nil || !bytes.HasPrefix(data[sent:], b) || r.Header.Get("Content-Range") != fmt.Sprintf("%d-%d", sent, sent+len(b)-1) {
			t.Fatal("repeated or missing bytes")
		}
		sent += len(b)
		return uploadResponse(r, 202, "/next", fmt.Sprintf("0-%d", sent-1)), nil
	})
	resp, err := newCNBUploadTransport(base, req.URL.Host).RoundTrip(req)
	if err != nil || sent != len(data) || patches != 2 || reopened != 1 {
		t.Fatalf("sent=%d patches=%d reopened=%d err=%v", sent, patches, reopened, err)
	}
	resp.Body.Close()
}

func TestCNBSourceDoesNotRetryDigestFailureOrCancellation(t *testing.T) {
	data := make([]byte, cnbMinChunk+1)
	for _, failure := range []error{errors.New("digest mismatch"), context.Canceled} {
		req := uploadRequest(t, t.Context(), data)
		n := len(data)
		if failure == context.Canceled {
			n = 123
		}
		req.Body = io.NopCloser(io.MultiReader(bytes.NewReader(data[:n]), iotest.ErrReader(failure)))
		req.GetBody = func() (io.ReadCloser, error) { t.Fatal("unexpected reopen"); return nil, nil }
		base := roundTripFunc(func(*http.Request) (*http.Response, error) { t.Fatal("unexpected upload"); return nil, nil })
		_, err := newCNBUploadTransport(base, req.URL.Host).RoundTrip(req)
		if !errors.Is(err, failure) {
			t.Fatalf("got %v; want %v", err, failure)
		}
	}
}

func TestCNBSourceReopenIsBounded(t *testing.T) {
	failure := errors.New("interrupted source")
	req := uploadRequest(t, t.Context(), make([]byte, cnbMinChunk+1))
	req.Body = io.NopCloser(iotest.ErrReader(failure))
	opens := 0
	req.GetBody = func() (io.ReadCloser, error) {
		opens++
		return io.NopCloser(iotest.ErrReader(failure)), nil
	}
	base := roundTripFunc(func(*http.Request) (*http.Response, error) { t.Fatal("unexpected upload"); return nil, nil })
	_, err := newCNBUploadTransport(base, req.URL.Host).RoundTrip(req)
	if !errors.Is(err, failure) || opens != 1 {
		t.Fatalf("opens=%d err=%v", opens, err)
	}
}

func TestCNBSpoolRejectsTerminalVerificationError(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	const size = 64 << 20
	failure := errors.New("source verification failed")
	body := io.MultiReader(&shortLivedSource{remaining: size}, iotest.ErrReader(failure))
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPatch, "https://registry.example/upload", body)
	if err != nil {
		t.Fatal(err)
	}
	req.ContentLength = size
	req.GetBody = func() (io.ReadCloser, error) { t.Fatal("must not retry a checksum failure"); return nil, nil }
	base := roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("must verify the staged layer before any PATCH")
		return nil, nil
	})
	_, err = newCNBUploadTransport(base, req.URL.Host).RoundTrip(req)
	if !errors.Is(err, failure) {
		t.Fatalf("got %v; want %v", err, failure)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatalf("left temporary files: %v %v", files, err)
	}
}
