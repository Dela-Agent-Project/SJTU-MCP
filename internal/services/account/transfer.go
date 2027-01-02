package account

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

func (s *Session) Send(ctx context.Context, method, target string, headers map[string]string, body io.Reader) (*http.Response, error) {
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
		if method != "GET" {
			return nil, Uncertain()
		}
		return nil, core.NewFailure(core.ErrNetwork)
	}
	return resp, nil
}

func Uncertain() error {
	return &core.Failure{Code: core.ErrResponse, Message: "未收到完整确认，可能已执行。请到原站核对，不要自动重试。"}
}

func CheckStatus(code int) error {
	switch code {
	case 401:
		return core.NewFailure(core.ErrExpired)
	case 403:
		return core.NewFailure(core.ErrDenied)
	case 404:
		return core.NewFailure(core.ErrNotFound)
	case 409:
		return &core.Failure{Code: core.ErrDenied, Message: "目标已存在或状态冲突。"}
	case 429:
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

func (s *Session) Request(ctx context.Context, method, target string, headers map[string]string, body io.Reader, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	r, e := s.Send(ctx, method, target, headers, body)
	if e != nil {
		return e
	}
	defer r.Body.Close()
	if e = CheckStatus(r.StatusCode); e != nil {
		return e
	}
	if out == nil {
		return nil
	}
	data, e := core.ReadBodyLimit(r.Body, 8<<20, core.ErrResponse)
	if e != nil || json.Unmarshal(data, out) != nil {
		if method != "GET" {
			return Uncertain()
		}
		return core.NewFailure(core.ErrResponse)
	}
	return nil
}

type Saved struct {
	Path  string `json:"path"`
	Bytes int64  `json:"bytes"`
}

// Stream to a private temporary file, then publish once without overwriting.
func SaveStream(ctx context.Context, dir, name string, r io.Reader, size, limit int64) (*Saved, error) {
	fail := core.NewFailure(core.ErrDownload)
	if !filepath.IsLocal(name) || filepath.Base(name) != name || size > limit {
		return nil, fail
	}
	f, e := os.CreateTemp(dir, ".transfer-*.part")
	if e != nil {
		return nil, fail
	}
	defer os.Remove(f.Name())
	n, e := io.Copy(f, io.LimitReader(r, limit+1))
	closeErr := f.Close()
	if e != nil || closeErr != nil || n > limit || size >= 0 && n != size {
		return nil, fail
	}
	if ctx.Err() != nil {
		return nil, core.NewFailure(core.ErrInterrupted)
	}
	path := filepath.Join(dir, name)
	if os.Link(f.Name(), path) != nil {
		return nil, fail
	}
	return &Saved{Path: path, Bytes: n}, nil
}

type Receipt struct {
	Action string `json:"action"`
	SHA256 string `json:"sha256,omitempty"`
}

func Result[T any](out *T, err error) (*T, string, error) {
	if err != nil {
		return nil, "", err
	}
	b, err := json.MarshalIndent(out, "", "  ")
	return out, string(b), err
}
