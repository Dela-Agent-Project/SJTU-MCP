package account

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

// Session supplies the signed-in service implementations with their common dependencies.
type Session struct {
	Store *core.Store
	HTTP  *http.Client
	Now   func() time.Time
}

func (c *Session) HTTPClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return core.NewManualHTTPClient()
}

func (c *Session) Time() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

// GetJSON performs a manual-redirect JSON GET with 20s timeout and 8 MiB response cap.
func (c *Session) GetJSON(ctx context.Context, target *url.URL, headers map[string]string) ([]byte, string, error) {
	if ctx.Err() != nil {
		return nil, "", core.NewFailure(core.ErrInterrupted)
	}
	reqCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, target.String(), nil)
	if err != nil {
		return nil, "", core.NewFailure(core.ErrNetwork)
	}
	req.Header.Set("Accept", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := c.HTTPClient().Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, "", core.NewFailure(core.ErrInterrupted)
		}
		return nil, "", core.NewFailure(core.ErrNetwork)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		switch resp.StatusCode {
		case http.StatusBadRequest:
			return nil, "", &core.Failure{Code: core.ErrResponse, Message: "服务拒绝了查询参数。请核对筛选条件或从最新列表重新选择编号。"}
		case http.StatusUnauthorized:
			return nil, "", core.NewFailure(core.ErrExpired)
		case http.StatusForbidden:
			return nil, "", core.NewFailure(core.ErrDenied)
		case http.StatusNotFound:
			return nil, "", core.NewFailure(core.ErrNotFound)
		case http.StatusTooManyRequests:
			return nil, "", core.NewFailure(core.ErrRateLimit)
		default:
			return nil, "", core.NewFailure(core.ErrNetwork)
		}
	}
	body, err := core.ReadBodyLimit(resp.Body, 8*1024*1024, core.ErrResponse)
	if err != nil {
		if core.IsFailureCode(err, core.ErrResponse) {
			return nil, "", err
		}
		if ctx.Err() != nil || errors.Is(err, context.Canceled) {
			return nil, "", core.NewFailure(core.ErrInterrupted)
		}
		return nil, "", core.NewFailure(core.ErrNetwork)
	}
	if !json.Valid(body) {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	return body, resp.Header.Get("Link"), nil
}
