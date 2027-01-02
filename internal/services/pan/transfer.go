package pan

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
)

func isPanStorageURL(u *url.URL) bool {
	if u == nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	host := strings.ToLower(u.Host)
	return host == "pan.sjtu.edu.cn" ||
		strings.HasSuffix(host, ".sjtu.edu.cn") ||
		strings.HasSuffix(host, ".myqcloud.com") ||
		strings.HasSuffix(host, ".tencentcos.cn")
}

// PanDownloadQuery describes a pan file download request.
type PanDownloadQuery struct {
	Path        string `json:"path" jsonschema:"目标文件的完整云盘绝对路径，例如 /课程/讲义.pdf。"`
	ConfirmSave bool   `json:"confirmSave" jsonschema:"确认保存到本机下载目录后设为 true。"`
}

// Download streams a file from SJTU Pan to the local download directory with no size cap.
func (c *Client) Download(ctx context.Context, q PanDownloadQuery) (*account.SavedFile, string, error) {
	p, err := cleanPath(q.Path)
	if err != nil || p == "" {
		return nil, "", &core.Failure{Code: core.ErrUsage, Message: "请指定要下载的非空云盘文件路径。"}
	}
	if !q.ConfirmSave {
		return nil, "", &core.Failure{Code: core.ErrUsage, Message: "下载前请先向用户确认要保存的云盘路径和文件名，再将 confirmSave 设为 true。"}
	}
	out, err := withSpace(ctx, c, func(s space) (*account.SavedFile, error) {
		resp, err := c.Send(ctx, http.MethodGet, s.endpoint("file", p, nil), nil, nil)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode/100 == 3 {
			_ = resp.Body.Close()
			target, locErr := resp.Location()
			if locErr != nil || !isPanStorageURL(target) {
				return nil, core.NewFailure(core.ErrDenied)
			}
			// Do not forward pan access tokens or cookies to object storage.
			resp, err = c.Send(ctx, http.MethodGet, target.String(), nil, nil)
			if err != nil {
				return nil, err
			}
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			if statusErr := account.CheckStatus(resp.StatusCode); statusErr != nil {
				return nil, statusErr
			}
			return nil, core.NewFailure(core.ErrResponse)
		}
		dir, err := c.Store.DownloadDir()
		if err != nil {
			return nil, err
		}
		name := account.LocalAttachmentFilename(account.SanitizeAttachmentName(p, "pan.download"))
		return account.SaveStream(ctx, dir, name, resp.Body, resp.ContentLength, 0)
	})
	if err != nil {
		return nil, "", err
	}
	return out, fmt.Sprintf("已将云盘文件 %s 下载到 %s（%s，%d 字节）。", displayPath(p), out.Path, formatBytes(out.Bytes), out.Bytes), nil
}

// PanUploadQuery describes a local-to-pan multipart upload request.
type PanUploadQuery struct {
	Path      string `json:"path" jsonschema:"目标文件的完整云盘绝对路径，例如 /课程/作业.pdf。"`
	LocalPath string `json:"localPath" jsonschema:"本机普通文件的绝对路径。"`
	Overwrite bool   `json:"overwrite,omitempty" jsonschema:"仅在用户明确要求覆盖同名文件时设为 true，默认 ask 不覆盖。"`
}

// PanUploadResult reports a completed pan upload.
type PanUploadResult struct {
	Action    string `json:"action"`
	Path      string `json:"path"`
	Bytes     int64  `json:"bytes"`
	SHA256    string `json:"sha256"`
	Overwrite bool   `json:"overwrite"`
}

const (
	uploadChunkSize = account.UploadChunk
	ticketBatchSize = 50
)

type uploadTicket struct {
	ConfirmKey string `json:"confirmKey"`
	Domain     string `json:"domain"`
	Path       string `json:"path"`
	UploadID   string `json:"uploadId"`
	Parts      map[string]struct {
		Headers map[string]string `json:"headers"`
	} `json:"parts"`
}

// Upload streams a local regular file to SJTU Pan in 4 MiB chunks with SHA-256 verification.
func (c *Client) Upload(ctx context.Context, q PanUploadQuery) (*PanUploadResult, string, error) {
	p, err := cleanPath(q.Path)
	if err != nil || p == "" {
		return nil, "", &core.Failure{Code: core.ErrUsage, Message: "请指定非空的目标云盘文件路径。"}
	}
	out, err := withSpace(ctx, c, func(s space) (*PanUploadResult, error) {
		f, err := account.OpenUpload(q.LocalPath, 0)
		if err != nil {
			return nil, err
		}
		defer f.File.Close()
		strategy := "ask"
		if q.Overwrite {
			strategy = "overwrite"
		}
		if err := c.uploadParts(ctx, s, p, strategy, f); err != nil {
			return nil, err
		}
		return &PanUploadResult{
			Action:    "upload",
			Path:      displayPath(p),
			Bytes:     f.Size,
			SHA256:    f.Digest,
			Overwrite: q.Overwrite,
		}, nil
	})
	if err != nil {
		return nil, "", err
	}
	mode := "默认不覆盖"
	if out.Overwrite {
		mode = "允许覆盖同名文件"
	}
	return out, fmt.Sprintf("已上传文件至交大云盘 %s（%s，%d 字节，%s）。\nSHA-256  %s", out.Path, formatBytes(out.Bytes), out.Bytes, mode, out.SHA256), nil
}

func (c *Client) uploadParts(ctx context.Context, s space, p, strategy string, f *account.Upload) error {
	var t uploadTicket
	h := sha256.New()
	count := max(1, int((f.Size+uploadChunkSize-1)/uploadChunkSize))
	for i := 1; i <= count; i++ {
		if (i-1)%ticketBatchSize == 0 {
			parts := make([]int, 0, min(ticketBatchSize, count-i+1))
			for n := i; n <= count && n < i+ticketBatchSize; n++ {
				parts = append(parts, n)
			}
			target := s.endpoint("file", p, url.Values{"multipart": {""}, "conflict_resolution_strategy": {strategy}})
			if i > 1 {
				target = s.endpoint("file", t.ConfirmKey, url.Values{"renew": {""}})
			}
			raw, err := c.change(ctx, http.MethodPost, target, map[string]any{"partNumberRange": parts})
			if err != nil {
				return err
			}
			t.Parts = nil
			if json.Unmarshal(raw, &t) != nil || t.ConfirmKey == "" || t.UploadID == "" || !strings.HasPrefix(t.Path, "/") {
				return core.NewFailure(core.ErrResponse)
			}
		}
		number := strconv.Itoa(i)
		u, err := url.Parse("https://" + t.Domain + t.Path)
		part, ok := t.Parts[number]
		if err != nil || !isPanStorageURL(u) || !strings.EqualFold(u.Host, t.Domain) || !ok {
			return core.NewFailure(core.ErrResponse)
		}
		u.RawQuery = url.Values{"partNumber": {number}, "uploadId": {t.UploadID}}.Encode()
		headers := make(map[string]string, len(part.Headers))
		for k, v := range part.Headers {
			switch strings.ToLower(k) {
			case "cookie", "proxy-authorization", "host", "content-length":
				continue
			}
			headers[k] = v
		}
		offset := int64(i-1) * uploadChunkSize
		data := make([]byte, min(int64(uploadChunkSize), f.Size-offset))
		if len(data) > 0 {
			if _, err = f.File.ReadAt(data, offset); err != nil {
				return core.NewFailure(core.ErrInvalidData)
			}
			if sha256.Sum256(data) != f.Chunks[i-1] {
				return core.NewFailure(core.ErrChanged)
			}
			h.Write(data)
		}
		if err = c.Request(ctx, http.MethodPut, u.String(), headers, bytes.NewReader(data), nil); err != nil {
			return err
		}
	}
	if fmt.Sprintf("%x", h.Sum(nil)) != f.Digest {
		return core.NewFailure(core.ErrChanged)
	}
	target := s.endpoint("file", t.ConfirmKey, url.Values{"confirm": {""}, "conflict_resolution_strategy": {strategy}})
	_, err := c.change(ctx, http.MethodPost, target, map[string]string{
		"localModificationTime": f.ModTime.UTC().Format(time.RFC3339Nano),
	})
	return err
}
