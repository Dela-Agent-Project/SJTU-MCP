package pan

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
)

func storage(u *url.URL) bool {
	return u != nil && u.Scheme == "https" && u.User == nil && u.Port() == "" && (u.Host == "pan.sjtu.edu.cn" || strings.HasSuffix(u.Host, ".sjtu.edu.cn") || strings.HasSuffix(u.Host, ".myqcloud.com") || strings.HasSuffix(u.Host, ".tencentcos.cn"))
}

type DownloadQuery struct {
	Path        string `json:"path"`
	ConfirmSave bool   `json:"confirmSave"`
}

func (c *Client) Download(ctx context.Context, q DownloadQuery) (*account.Saved, string, error) {
	p, e := clean(q.Path)
	if e != nil || p == "" || !q.ConfirmSave {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	return use(ctx, c, func(s space, _ string) (*account.Saved, error) {
		resp, e := c.Send(ctx, "GET", s.endpoint("file", p, nil), nil, nil)
		if e != nil {
			return nil, e
		}
		if resp.StatusCode/100 == 3 {
			resp.Body.Close()
			target, e := resp.Location()
			if e != nil || !storage(target) {
				return nil, core.NewFailure(core.ErrDenied)
			}
			resp, e = c.Send(ctx, "GET", target.String(), nil, nil)
			if e != nil {
				return nil, e
			}
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return nil, core.NewFailure(core.ErrResponse)
		}
		dir, e := c.Store.DownloadDir()
		if e != nil {
			return nil, e
		}
		name := account.LocalAttachmentFilename(account.SanitizeAttachmentName(p, "pan.download"))
		return account.SaveStream(ctx, dir, name, resp.Body, resp.ContentLength, 16<<30)
	})
}

type UploadQuery struct {
	Path      string `json:"path" jsonschema:"目标文件的完整云盘路径。"`
	LocalPath string `json:"localPath" jsonschema:"本人指定的本机普通文件绝对路径。"`
	Overwrite bool   `json:"overwrite,omitempty" jsonschema:"仅在明确要求替换时设为 true。"`
}

const chunk = account.UploadChunk

type ticket struct {
	ConfirmKey string
	Domain     string
	Path       string
	UploadID   string
	Parts      map[string]struct{ Headers map[string]string }
}

func (c *Client) Upload(ctx context.Context, q UploadQuery) (*account.Receipt, string, error) {
	p, e := clean(q.Path)
	if e != nil || p == "" {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	return use(ctx, c, func(s space, id string) (*account.Receipt, error) {
		f, e := account.OpenUpload(q.LocalPath, 16<<30)
		if e != nil {
			return nil, e
		}
		defer f.File.Close()
		strategy := "ask"
		if q.Overwrite {
			strategy = "overwrite"
		}
		if e = c.Store.Approve(ctx, core.ServicePan, id, "交大云盘 · 上传文件", map[string]any{"space": s.Space, "file": f, "destination": p, "conflict": strategy}); e != nil {
			return nil, e
		}
		if e = c.uploadParts(ctx, s, p, strategy, f); e != nil {
			return nil, e
		}
		return &account.Receipt{Action: "upload", SHA256: f.Digest}, nil
	})
}

func (c *Client) uploadParts(ctx context.Context, s space, p, strategy string, f *account.Upload) error {
	var t ticket
	h := sha256.New()
	count := max(1, int((f.Size+chunk-1)/chunk))
	for i := 1; i <= count; i++ {
		if (i-1)%50 == 0 {
			parts := []int{}
			for n := i; n <= count && n < i+50; n++ {
				parts = append(parts, n)
			}
			target := s.endpoint("file", p, url.Values{"multipart": {""}, "conflict_resolution_strategy": {strategy}})
			if i > 1 {
				target = s.endpoint("file", t.ConfirmKey, url.Values{"renew": {""}})
			}
			raw, e := c.change(ctx, "POST", target, map[string]any{"partNumberRange": parts})
			if e != nil {
				return e
			}
			t.Parts = nil
			if json.Unmarshal(raw, &t) != nil || t.ConfirmKey == "" || t.UploadID == "" || !strings.HasPrefix(t.Path, "/") {
				return core.NewFailure(core.ErrResponse)
			}
		}
		number := strconv.Itoa(i)
		u, e := url.Parse("https://" + t.Domain + t.Path)
		part, ok := t.Parts[number]
		if e != nil || !storage(u) || u.Host != t.Domain || !ok {
			return core.NewFailure(core.ErrResponse)
		}
		u.RawQuery = url.Values{"partNumber": {number}, "uploadId": {t.UploadID}}.Encode()
		headers := map[string]string{}
		for k, v := range part.Headers {
			switch strings.ToLower(k) {
			case "cookie", "proxy-authorization", "host", "content-length":
				continue
			}
			headers[k] = v
		}
		offset := int64(i-1) * chunk
		data := make([]byte, min(chunk, f.Size-offset))
		if _, e = f.File.ReadAt(data, offset); e != nil {
			return core.NewFailure(core.ErrInvalidData)
		}
		if len(data) > 0 && sha256.Sum256(data) != f.Chunks[i-1] {
			return core.NewFailure(core.ErrChanged)
		}
		h.Write(data)
		if e = c.Request(ctx, "PUT", u.String(), headers, bytes.NewReader(data), nil); e != nil {
			return e
		}
	}
	if fmt.Sprintf("%x", h.Sum(nil)) != f.Digest {
		return core.NewFailure(core.ErrChanged)
	}
	target := s.endpoint("file", t.ConfirmKey, url.Values{"confirm": {""}, "conflict_resolution_strategy": {strategy}})
	_, e := c.change(ctx, "POST", target, map[string]string{"localModificationTime": f.ModTime.UTC().Format(time.RFC3339Nano)})
	return e
}
