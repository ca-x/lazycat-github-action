package action

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lib-x/lzc-toolkit-go/appstore"
	"github.com/lib-x/lzc-toolkit-go/auth"
)

type copyRoundTrip func(*http.Request) (*http.Response, error)

func (f copyRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestCopyProgressBackoff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := imageCopyHTTPClient(nil)
		starts, polls := 0, 0
		start := time.Now()
		c.Transport = imageCopyTransport{base: copyRoundTrip(func(r *http.Request) (*http.Response, error) {
			resp := &http.Response{StatusCode: 200, Body: http.NoBody}
			if strings.HasSuffix(r.URL.Path, "/copy") {
				starts++
				time.Sleep(31 * time.Second)
				return resp, nil
			}
			polls++
			switch polls {
			case 1:
				return nil, io.ErrUnexpectedEOF
			case 2:
				resp.StatusCode = 503
			default:
				resp.Body = io.NopCloser(strings.NewReader(`{"finished":true,"lzc_image":"registry.lazycat.cloud/demo:1"}`))
			}
			return resp, nil
		})}
		client := appstore.New(appstore.Options{HTTPClient: c, Token: auth.StaticToken("test")})
		_, err := client.CopyImage(t.Context(), appstore.CopyImageRequest{Image: "demo:1"})
		if err != nil || starts != 1 || polls != 3 || time.Since(start) != 37*time.Second {
			t.Fatalf("starts=%d polls=%d elapsed=%v err=%v", starts, polls, time.Since(start), err)
		}
	})
}
func TestCopyRetryStops(t *testing.T) {
	for _, tc := range []struct {
		status, want int
		cancel       bool
	}{{403, 1, false}, {503, 3, false}, {429, 1, true}} {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tc.cancel {
				time.AfterFunc(time.Second, cancel)
			}
			calls := 0
			tr := imageCopyTransport{base: copyRoundTrip(func(*http.Request) (*http.Response, error) {
				calls++
				return &http.Response{StatusCode: tc.status, Body: http.NoBody}, nil
			})}
			req, _ := http.NewRequestWithContext(ctx, "GET", "https://example.org", nil)
			resp, err := tr.RoundTrip(req)
			if resp != nil {
				resp.Body.Close()
			}
			if calls != tc.want || !errors.Is(err, ctx.Err()) {
				t.Fatalf("calls=%d err=%v", calls, err)
			}
		})
	}
}

func TestCopyRetriesAfterFullAttemptTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := imageCopyHTTPClient(nil)
		calls := 0
		start := time.Now()
		c.Transport = imageCopyTransport{base: copyRoundTrip(func(r *http.Request) (*http.Response, error) {
			calls++
			if calls < 3 {
				<-r.Context().Done()
				return nil, r.Context().Err()
			}
			time.Sleep(299 * time.Second)
			return &http.Response{StatusCode: 200, Body: http.NoBody}, r.Context().Err()
		})}
		req, _ := http.NewRequestWithContext(t.Context(), "GET", "https://example.org/copy", nil)
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if calls != 3 || time.Since(start) != 905*time.Second {
			t.Fatalf("calls=%d elapsed=%v", calls, time.Since(start))
		}
	})
}
