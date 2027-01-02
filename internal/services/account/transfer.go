package account

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

// Send executes an HTTP request using the session transport without following redirects.
// Failed non-GET requests return Uncertain so callers do not automatically retry writes.
func (s *Session) Send(ctx context.Context, method, target string, headers map[string]string, body io.Reader) (*http.Response, error) {
	if ctx.Err() != nil {
		if method != http.MethodGet {
			return nil, Uncertain()
		}
		return nil, core.NewFailure(core.ErrInterrupted)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, core.NewFailure(core.ErrResponse)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	client := core.NewManualHTTPClient()
	client.Transport = s.HTTPClient().Transport
	resp, err := client.Do(req)
	if err != nil {
		if method != http.MethodGet {
			return nil, Uncertain()
		}
		if ctx.Err() != nil {
			return nil, core.NewFailure(core.ErrInterrupted)
		}
		return nil, core.NewFailure(core.ErrNetwork)
	}
	return resp, nil
}

// Uncertain reports that a state-changing request may have completed without confirmation.
func Uncertain() error {
	return &core.Failure{Code: core.ErrResponse, Message: "未收到完整确认，可能已执行。请到原站核对，不要自动重试。"}
}

// CheckStatus maps HTTP status codes to safe local failures.
func CheckStatus(code int) error {
	switch code {
	case http.StatusUnauthorized:
		return core.NewFailure(core.ErrExpired)
	case http.StatusForbidden:
		return core.NewFailure(core.ErrDenied)
	case http.StatusNotFound:
		return core.NewFailure(core.ErrNotFound)
	case http.StatusConflict:
		return &core.Failure{Code: core.ErrDenied, Message: "目标已存在或状态冲突。"}
	case http.StatusTooManyRequests:
		return core.NewFailure(core.ErrRateLimit)
	}
	if code >= 500 {
		return Uncertain()
	}
	if code < 200 || code >= 300 {
		return core.NewFailure(core.ErrResponse)
	}
	return nil
}

// Request sends an HTTP request with a 90s timeout, checks its status, and optionally
// decodes up to 8 MiB of JSON into out.
func (s *Session) Request(ctx context.Context, method, target string, headers map[string]string, body io.Reader, out any) error {
	reqCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	r, err := s.Send(reqCtx, method, target, headers, body)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if err = CheckStatus(r.StatusCode); err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	data, err := core.ReadBodyLimit(r.Body, 8<<20, core.ErrResponse)
	if err != nil || json.Unmarshal(data, out) != nil {
		if method != http.MethodGet {
			return Uncertain()
		}
		return core.NewFailure(core.ErrResponse)
	}
	return nil
}
