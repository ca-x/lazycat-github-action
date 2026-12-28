package action

import (
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"time"
)

// Retry individual SDK requests so a failed progress poll never restarts a copy.
func imageCopyHTTPClient(logger *slog.Logger) *http.Client {
	return &http.Client{Timeout: 5 * time.Minute, Transport: imageCopyTransport{http.DefaultTransport, logger}}
}

type imageCopyTransport struct {
	base   http.RoundTripper
	logger *slog.Logger
}

func (t imageCopyTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method != http.MethodGet || req.Body != nil {
		return t.base.RoundTrip(req)
	}
	ctx := req.Context()
	for attempt := 1; ; attempt++ {
		resp, err := t.base.RoundTrip(req.Clone(ctx))
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		reason := copyRetryReason(status, err)
		if reason == "" || ctx.Err() != nil || attempt >= 3 {
			if t.logger != nil && (err != nil || status >= 400) {
				t.logger.Warn("LazyCat image request failed", "attempt", attempt, "status", status, "reason", reason, "context", ctx.Err())
			}
			return resp, err
		}
		respDelay := 2 * time.Second << (attempt - 1)
		if resp != nil {
			resp.Body.Close()
		}
		if t.logger != nil {
			t.logger.Warn("retrying LazyCat image request", "attempt", attempt, "status", status, "reason", reason, "delay", respDelay)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(respDelay):
		}
	}
}

func copyRetryReason(status int, err error) string {
	if err != nil {
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return "timeout"
		}
		var op *net.OpError
		if errors.As(err, &op) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return "network"
		}
		return ""
	}
	switch status {
	case 408, 429, 500, 502, 503, 504:
		return http.StatusText(status)
	}
	return ""
}
