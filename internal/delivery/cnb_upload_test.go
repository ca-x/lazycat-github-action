package delivery

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestCNBUploadChunkProtocol(t *testing.T) {
	// In particular, a reader may only report a digest mismatch on the
	// read *after* delivering the last byte of the advertised size.
	data := make([]byte, cnbChunkSize+1)
	data[cnbChunkSize] = 42
	badDigest := errors.New("source verification failed with sensitive details")
	for _, tc := range []struct {
		name, location, ack string
		body                io.Reader
		wantErr             string
	}{
		{"rotate location", "/next?step=2", "bytes=0-8388607", bytes.NewReader(data), ""},
		{"unsafe location", "//other.example/sensitive", "0-8388607", bytes.NewReader(data), "unsafe upload location"},
		{"wrong offset", "/next", "0-7", bytes.NewReader(data), "unexpected acknowledged range"},
		{"truncated", "/next", "0-8388607", bytes.NewReader(data[:cnbChunkSize]), "size mismatch"},
		{"bad digest", "/next", "0-8388607", io.MultiReader(bytes.NewReader(data), iotest.ErrReader(badDigest)), "source layer read failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequestWithContext(t.Context(), http.MethodPatch, "https://registry.example/start", tc.body)
			if err != nil {
				t.Fatal(err)
			}
			req.ContentLength = int64(len(data))
			calls := 0
			base := roundTripFunc(func(part *http.Request) (*http.Response, error) {
				defer part.Body.Close()
				calls++
				resp := &http.Response{Request: part, StatusCode: http.StatusAccepted, Header: http.Header{}, Body: http.NoBody}
				if calls == 1 {
					if part.ContentLength != cnbChunkSize || part.Header.Get("Content-Range") != "0-8388607" {
						t.Fatal("invalid first chunk")
					}
					resp.Header.Set("Range", tc.ack)
					resp.Header.Set("Location", tc.location)
					return resp, nil
				}
				last, err := io.ReadAll(part.Body)
				if tc.wantErr != "" || calls != 2 || part.URL.String() != "https://registry.example/next?step=2" ||
					part.Header.Get("Content-Range") != "8388608-8388608" || part.ContentLength != 1 || err != nil || !bytes.Equal(last, []byte{42}) {
					t.Fatal("unexpected second chunk or upload location")
				}
				resp.Header.Set("Range", "0-8388608")
				resp.Header.Set("Location", "?step=commit")
				return resp, nil
			})
			resp, err := newCNBUploadTransport(base, req.URL.Host).RoundTrip(req)
			if tc.wantErr != "" {
				if calls != 1 || err == nil || !strings.Contains(err.Error(), tc.wantErr) || strings.Contains(err.Error(), "sensitive") {
					t.Fatalf("unexpected calls=%d, err=%v", calls, err)
				}
				return
			}
			if err != nil || calls != 2 || resp.Header.Get("Location") != "https://registry.example/next?step=commit" {
				t.Fatalf("missing final location, calls=%d err=%v", calls, err)
			}
			resp.Body.Close()
		})
	}
}

func TestCNBWindowLatency(t *testing.T) {
	w := cnbWindow{size: cnbChunkSize}
	for i, step := range []struct{ seconds, wantMiB int64 }{
		{1, 8}, {5, 8}, {2, 8}, {4, 16}, {1, 16}, {1, 16},
		{15, 8}, {19, 4}, {23, 2}, {16, 1}, {20, 1}, {3, 1}, {3, 2},
	} {
		w.accepted(w.size, time.Duration(step.seconds)*time.Second)
		if w.size != step.wantMiB<<20 {
			t.Fatalf("step %d: size=%d, want %d MiB", i, w.size, step.wantMiB)
		}
	}
}

func uploadRequest(t *testing.T, ctx context.Context, data []byte) *http.Request {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodPatch, "https://registry.example/upload", bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Authorization", "test")
	return req
}

func uploadResponse(req *http.Request, code int, location, ack string) *http.Response {
	return &http.Response{Request: req, StatusCode: code, Body: http.NoBody,
		Header: http.Header{"Location": {location}, "Range": {ack}}}
}

func TestCNBUploadReconcilesLostAck(t *testing.T) {
	const tail = 6 << 20
	data := make([]byte, cnbChunkSize+tail)
	for i := range data {
		data[i] = byte(i % 251)
	}
	for _, tc := range []struct {
		name                        string
		stored, status, wantPatches int
	}{
		{"timeout after full write", tail, 0, 2},
		{"partial write", 12345, 502, 4},
		{"no write", 0, 416, 4},
		{"rate limited", 0, 429, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				req := uploadRequest(t, t.Context(), data)
				offset, patches, probes := 0, 0, 0
				var failedAt time.Time
				base := roundTripFunc(func(r *http.Request) (*http.Response, error) {
					if r.Header.Get("Authorization") != "test" || r.URL.Host != req.URL.Host {
						t.Fatal("missing credentials or unexpected host")
					}
					if r.Method == http.MethodGet {
						probes++
						if r.URL.Path != "/chunk" || r.Body != nil || r.ContentLength != 0 || r.Header.Get("Content-Range") != "" || r.Header.Get("Content-Type") != "" {
							t.Fatal("invalid status request")
						}
						if tc.status == 429 && time.Since(failedAt) < 2*time.Second {
							t.Fatal("ignored Retry-After")
						}
						return uploadResponse(r, 204, "/resumed", fmt.Sprintf("0-%d", offset-1)), nil
					}
					defer r.Body.Close()
					patches++
					if patches > 2 && (probes != 1 || r.URL.Path != "/resumed" || r.ContentLength > cnbChunkSize/2) {
						t.Fatal("did not probe and shrink before resuming")
					}
					end := offset + int(r.ContentLength)
					if end > len(data) || r.Header.Get("Content-Range") != fmt.Sprintf("%d-%d", offset, end-1) {
						t.Fatalf("wrong range %q at offset %d", r.Header.Get("Content-Range"), offset)
					}
					if actual, err := io.ReadAll(r.Body); err != nil || !bytes.Equal(actual, data[offset:end]) {
						t.Fatal("wrong bytes")
					}
					if patches == 2 {
						offset += tc.stored
						failedAt = time.Now()
						if tc.status == 0 {
							<-r.Context().Done()
							return nil, r.Context().Err()
						}
						resp := uploadResponse(r, tc.status, "", "")
						if tc.status == 429 {
							resp.Header.Set("Retry-After", "2")
						}
						return resp, nil
					}
					offset = end
					next := "/resumed"
					if patches == 1 {
						next = "/chunk"
					}
					return uploadResponse(r, 202, next, fmt.Sprintf("0-%d", offset-1)), nil
				})
				resp, err := newCNBUploadTransport(base, req.URL.Host).RoundTrip(req)
				if err != nil || patches != tc.wantPatches || probes != 1 || offset != len(data) || resp.Header.Get("Location") != "https://registry.example/resumed" {
					t.Fatalf("patches=%d probes=%d offset=%d err=%v", patches, probes, offset, err)
				}
				resp.Body.Close()
			})
		})
	}
}

func TestCNBUploadRecoveryStopsSafely(t *testing.T) {
	data := make([]byte, cnbMinChunk+100)
	for _, tc := range []struct {
		name                            string
		patch, status                   int
		ack, location, retryAfter, want string
		patches, probes                 int
		restart                         bool
	}{
		{"forbidden", 403, 0, "", "", "", "PATCH HTTP 403", 1, 0, false},
		{"too large at minimum", 413, 0, "", "", "", "PATCH HTTP 413", 2, 0, false},
		{"long backoff", 429, 0, "", "", "31", "PATCH HTTP 429", 1, 0, false},
		{"status denied", 408, 403, "", "", "", "GET HTTP 403", 1, 1, false},
		{"expired session", 504, 404, "", "", "", "GET HTTP 404", 1, 1, true},
		{"ambiguous initial offset", 502, 204, "0-0", "/next", "", "ambiguous", 1, 1, true},
		{"missing cursor", 500, 204, "", "/next", "", "inconsistent range", 1, 1, false},
		{"out of bounds", 416, 204, "0-9999999", "/next", "", "inconsistent range", 1, 1, false},
		{"cross origin", 500, 204, "0-50", "//other.example/path", "", "unsafe upload location", 1, 1, false},
		{"exhausted", 503, 204, "0-50", "/next", "", "PATCH HTTP 503", 4, 3, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				req := uploadRequest(t, t.Context(), data)
				patches, probes := 0, 0
				base := roundTripFunc(func(r *http.Request) (*http.Response, error) {
					if r.Method == http.MethodGet {
						probes++
						return uploadResponse(r, tc.status, tc.location, tc.ack), nil
					}
					r.Body.Close()
					patches++
					resp := uploadResponse(r, tc.patch, "", "")
					resp.Header.Set("Retry-After", tc.retryAfter)
					return resp, nil
				})
				_, err := newCNBUploadTransport(base, req.URL.Host).RoundTrip(req)
				var failure *cnbError
				if !errors.As(err, &failure) || failure.Temporary() != tc.restart || !strings.Contains(err.Error(), tc.want) || patches != tc.patches || probes != tc.probes {
					t.Fatalf("patches=%d probes=%d error=%v", patches, probes, err)
				}
			})
		})
	}
}

func TestCNBUploadCancellationDoesNotProbe(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	req := uploadRequest(t, ctx, make([]byte, cnbMinChunk+1))
	calls := 0
	base := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		r.Body.Close()
		cancel()
		return nil, io.EOF
	})
	_, err := newCNBUploadTransport(base, req.URL.Host).RoundTrip(req)
	if !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatalf("calls=%d error=%v", calls, err)
	}
}
