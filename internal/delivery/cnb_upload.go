package delivery

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

const (
	cnbMinChunk      = 1 << 20
	cnbChunkSize     = 8 << 20
	cnbMaxChunk      = 16 << 20
	cnbRecoveryLimit = 3
)

// One controller per upload session. Only destination latency counts: a slow
// source should not make us split perfectly healthy writes into tiny requests.
type cnbWindow struct {
	size int64
	fast int
}

func (w *cnbWindow) shrink(size int64) {
	w.size = max(cnbMinChunk, size/2)
	w.fast = 0
}

func (w *cnbWindow) accepted(size int64, elapsed time.Duration) {
	switch {
	case elapsed >= 15*time.Second:
		w.shrink(w.size)
	case size == w.size && elapsed <= 4*time.Second:
		w.fast++
		if w.fast == 2 {
			w.size = min(cnbMaxChunk, 2*w.size)
			w.fast = 0
		}
	default:
		w.fast = 0
	}
}

// go-containerregistry normally streams a whole layer in one PATCH. Split only
// large CNB uploads. The registry client still owns auth, HEAD reuse, starting
// a fresh session, the digest PUT and manifest publication.
type cnbUploadTransport struct {
	base    http.RoundTripper
	host    string
	ceiling atomic.Int64
}

func newCNBUploadTransport(base http.RoundTripper, host string) *cnbUploadTransport {
	t := &cnbUploadTransport{base: base, host: host}
	t.ceiling.Store(cnbMaxChunk)
	return t
}

// Concurrent layers and fresh sessions in this one copy should not all have
// to rediscover the same request limit. Never persist it across deliveries.
func (t *cnbUploadTransport) limit(size int64) {
	for prev := t.ceiling.Load(); size < prev; prev = t.ceiling.Load() {
		if t.ceiling.CompareAndSwap(prev, size) {
			return
		}
	}
}

func (t *cnbUploadTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method != http.MethodPatch || req.URL.Host != t.host || req.Body == nil ||
		req.ContentLength <= cnbMinChunk || req.Header.Get("Content-Range") != "" {
		return t.base.RoundTrip(req)
	}
	source := &cnbSource{ctx: req.Context(), body: req.Body, reopen: req.GetBody, size: req.ContentLength}
	defer source.close()
	if err := source.prepare(); err != nil {
		return nil, err
	}
	w := cnbWindow{size: cnbChunkSize}
	location := req.URL
	var pending []byte
	var offset int64
	recoveries := 0
	for offset < req.ContentLength {
		if err := req.Context().Err(); err != nil {
			return nil, err
		}
		w.size = min(w.size, t.ceiling.Load())
		if len(pending) == 0 {
			data, err := readCNBChunk(source, w.size, req.ContentLength-offset)
			if err != nil {
				return nil, err
			}
			pending = data
		}
		size := min(w.size, int64(len(pending)))
		start := time.Now()
		resp, err := t.send(req, location, offset, pending[:size])
		elapsed := time.Since(start)
		if req.Context().Err() != nil {
			return nil, req.Context().Err()
		}
		var accepted int64
		switch {
		case err == nil && resp.StatusCode == http.StatusAccepted:
			accepted = offset + size
			// Some registries omit Range on successful PATCH. If present it
			// must agree exactly; a status probe always needs an explicit Range.
			if ack := resp.Header.Get("Range"); ack != "" && strings.TrimPrefix(ack, "bytes=") != fmt.Sprintf("0-%d", accepted-1) {
				return nil, &cnbError{detail: "CNB chunk upload: unexpected acknowledged range"}
			}
			w.accepted(size, elapsed)
		case err == nil && resp.StatusCode == http.StatusRequestEntityTooLarge && size > cnbMinChunk:
			// Explicit rejection: keep the same starting byte, but never probe
			// above this new ceiling again in this session.
			w.shrink(size)
			t.limit(w.size)
			continue
		case err != nil || uncertainPatch(resp.StatusCode):
			// A lost acknowledgement is not evidence that the write failed.
			// Only discard the prefix confirmed by the registry's upload cursor.
			failure := patchFailure(resp, err)
			if recoveries == cnbRecoveryLimit {
				return nil, failure
			}
			if err := waitCNBRecovery(req.Context(), resp, recoveries); err != nil {
				return nil, err
			}
			recoveries++
			w.shrink(w.size)
			var probeErr *cnbError
			resp, accepted, probeErr = t.status(req, location, offset, offset+size)
			if probeErr != nil {
				if probeErr.restart {
					t.limit(w.size)
				}
				return nil, &cnbError{
					detail: fmt.Sprintf("%s at byte %d; %s", failure, offset, probeErr),
					cause:  probeErr, restart: probeErr.restart,
				}
			}
		default:
			return nil, patchFailure(resp, err)
		}
		// Location can change on every response. These headers already carry
		// credentials, so never forward them across origins or redirects.
		next, err := resp.Location()
		if err != nil || next.Scheme != req.URL.Scheme || next.Host != req.URL.Host || next.User != nil || next.Fragment != "" {
			return nil, &cnbError{detail: "CNB chunk upload: missing or unsafe upload location"}
		}
		location = next
		pending = pending[accepted-offset:]
		offset = accepted
	}
	// Present the normal successful PATCH contract, including the latest URL
	// for the client's digest PUT, even if the final ACK came from a GET.
	return &http.Response{Request: req, StatusCode: http.StatusAccepted, Body: http.NoBody,
		Header: http.Header{"Location": {location.String()}, "Range": {fmt.Sprintf("0-%d", offset-1)}},
	}, nil
}

func readCNBChunk(body io.Reader, size, remaining int64) ([]byte, error) {
	size = min(size, remaining)
	limit := size
	if size == remaining {
		limit++ // read through EOF to trigger source digest verification
	}
	var data bytes.Buffer
	data.Grow(int(limit) + bytes.MinRead)
	n, err := data.ReadFrom(io.LimitReader(body, limit))
	if err != nil {
		return nil, cnbFailure("CNB source layer read failed", err)
	}
	if n != size {
		return nil, &cnbError{detail: "CNB source layer size mismatch", cause: io.ErrUnexpectedEOF}
	}
	return data.Bytes(), nil
}

// Only response headers are needed. Close each body before releasing the
// deadline and never expose response text or signed session URLs to logs.
func (t *cnbUploadTransport) send(req *http.Request, location *url.URL, offset int64, data []byte) (*http.Response, error) {
	ctx, cancel := context.WithTimeout(req.Context(), time.Minute)
	defer cancel()
	part := req.Clone(ctx)
	part.URL = location
	part.GetBody = nil
	part.ContentLength = int64(len(data))
	if data == nil {
		part.Method = http.MethodGet
		part.Body = nil
		part.Header.Del("Content-Type")
		part.Header.Del("Content-Range")
	} else {
		part.Body = io.NopCloser(bytes.NewReader(data))
		part.Header.Set("Content-Range", fmt.Sprintf("%d-%d", offset, offset+part.ContentLength-1))
	}
	resp, err := t.base.RoundTrip(part)
	if err == nil {
		resp.Body.Close()
	}
	return resp, err
}

func uncertainPatch(code int) bool {
	return code == http.StatusRequestTimeout || code == http.StatusRequestedRangeNotSatisfiable ||
		code == http.StatusTooManyRequests || code == 499 || code >= 500
}

func patchFailure(resp *http.Response, err error) error {
	if err != nil {
		return cnbFailure("CNB chunk upload failed", err)
	}
	return &cnbError{detail: fmt.Sprintf("CNB push failed: PATCH HTTP %d", resp.StatusCode)}
}

func waitCNBRecovery(ctx context.Context, resp *http.Response, attempt int) error {
	delay := (250 * time.Millisecond) << attempt
	if resp != nil {
		value := resp.Header.Get("Retry-After")
		if seconds, err := strconv.ParseUint(value, 10, 32); err == nil {
			delay = max(delay, time.Duration(seconds)*time.Second)
		} else if date, err := http.ParseTime(value); err == nil {
			delay = max(delay, time.Until(date))
		}
		if delay > 30*time.Second {
			return patchFailure(resp, nil)
		}
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(delay):
		return nil
	}
}

func (t *cnbUploadTransport) status(req *http.Request, location *url.URL, start, end int64) (*http.Response, int64, *cnbError) {
	resp, err := t.send(req, location, 0, nil)
	if err != nil {
		return nil, 0, cnbFailure("CNB upload status failed", err)
	}
	if resp.StatusCode != http.StatusNoContent {
		// A lost/unsupported session may only be retried from a fresh POST
		// by the registry client's bounded layer retry, never in-place.
		return nil, 0, &cnbError{detail: fmt.Sprintf("CNB upload status failed: GET HTTP %d", resp.StatusCode),
			restart: resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed}
	}
	ack := strings.TrimPrefix(resp.Header.Get("Range"), "bytes=")
	last, ok := strings.CutPrefix(ack, "0-")
	n, err := strconv.ParseUint(last, 10, 63)
	if !ok || err != nil || int64(n) < start-1 || int64(n) >= end {
		return nil, 0, &cnbError{detail: "CNB upload status: missing or inconsistent range"}
	}
	if start == 0 && n == 0 {
		// 0-0 can mean either an empty upload or one stored byte.
		return nil, 0, &cnbError{detail: "CNB upload status: ambiguous initial range", restart: true}
	}
	return resp, int64(n) + 1, nil
}
