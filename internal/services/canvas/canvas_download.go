package canvas

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
)

const maxCanvasDocument int64 = 100 << 20

type CanvasDownloadQuery struct {
	Course      int  `json:"course" jsonschema:"文件所在的 Canvas 课程 id。"`
	File        int  `json:"file" jsonschema:"list_canvas_files 返回的文件 id，或作业要求中 linkedFiles 的单个 id。"`
	Assignment  *int `json:"assignment,omitempty" jsonschema:"下载作业附件时传入同一课程的 assignmentId。保存前将重新核对作业说明中的文件编号。"`
	ConfirmSave bool `json:"confirmSave" jsonschema:"须先取得用户本次确认。访问可能计入课程进度，课件将明文保存在本机。"`
}

type CanvasDownload struct {
	Course  int    `json:"course"`
	File    int    `json:"file"`
	Path    string `json:"path"`
	Bytes   int64  `json:"bytes"`
	Warning string `json:"warning,omitempty"`
}

// Never forward a bearer token to a URL supplied by a caller, a different
// Canvas resource or a storage redirect.
func canvasDownloadURL(raw string, q CanvasDownloadQuery) string {
	if strings.HasPrefix(raw, "/") {
		raw = canvasOrigin + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Fragment != "" || u.Scheme+"://"+u.Host != canvasOrigin {
		return ""
	}
	path := fmt.Sprintf("/files/%d/download", q.File)
	if u.EscapedPath() != path && u.EscapedPath() != fmt.Sprintf("/courses/%d%s", q.Course, path) {
		return ""
	}
	args, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return ""
	}
	for key, v := range args {
		if len(v) != 1 || key != "download" && key != "download_frd" && key != "verifier" {
			return ""
		}
	}
	return u.String()
}

func canvasDocumentType(name, display, content string) string {
	for _, s := range []string{name, display} {
		switch ext := strings.ToLower(filepath.Ext(s)); ext {
		case ".pdf", ".pptx", ".docx", ".xlsx":
			return ext
		}
	}
	switch strings.ToLower(content) {
	case "application/pdf":
		return ".pdf"
	case "application/vnd.openxmlformats-officedocument.presentationml.presentation":
		return ".pptx"
	case "application/vnd.openxmlformats-officedocument.wordprocessingml.document":
		return ".docx"
	case "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet":
		return ".xlsx"
	}
	return ""
}

func removeCanvasTemp(path string) string {
	if path != "" {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return "临时文件可能仍含明文课件，请检查 SJTU-MCP 数据目录下的 downloads/" + filepath.Base(path) + " 并手动清理。"
		}
	}
	return ""
}

// Account verification in WithCredential must complete before the final link
// is created. The temporary file is removed on all normal error paths.
func (c *Client) DownloadCanvasFile(ctx context.Context, q CanvasDownloadQuery) (out *CanvasDownload, text string, err error) {
	if q.Course <= 0 || q.File <= 0 || (q.Assignment != nil && *q.Assignment <= 0) {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	if !q.ConfirmSave {
		return nil, "", &core.Failure{Code: core.ErrUsage, Message: "Canvas 可能记录查看进度，课件将明文保存到本机。请先征得本次确认，再传 confirmSave=true（命令行加 --confirm-save）。"}
	}
	var pending string
	defer func() {
		if warning := removeCanvasTemp(pending); warning != "" {
			if err != nil {
				f := core.SafeFailure(err)
				err = &core.Failure{Code: f.Code, Message: f.Message + warning}
			} else if out != nil {
				out.Warning = warning
				text += warning
			}
		}
	}()
	out, err = core.WithCredential(ctx, c.Store, core.ServiceCanvas, core.ValidateToken, func(token, _ string) (*CanvasDownload, error) {
		// Preserve the transport, never a cookie jar or implicit redirects.
		client := core.NewManualHTTPClient()
		client.Transport = c.HTTPClient().Transport
		site := &Client{Session: account.Session{HTTP: client}}
		// A caller-supplied assignment ID alone cannot authorize a hidden file.
		// Recheck the current description before requesting any file metadata.
		if q.Assignment != nil {
			assignment, err := site.canvasVisibleAssignment(ctx, token, CanvasRequirementsQuery{Course: q.Course, Assignment: *q.Assignment})
			if err != nil {
				return nil, err
			}
			files, _ := canvasAssignmentFiles(assignment.Description, q.Course)
			if !slices.ContainsFunc(files, func(f CanvasAssignmentFile) bool { return f.ID == q.File }) {
				return nil, &core.Failure{Code: core.ErrDenied, Message: "这份作业当前的附件列表中没有该文件，请重新查询作业要求。"}
			}
		}
		target, _ := url.Parse(fmt.Sprintf("%scourses/%d/files/%d", canvasAPI, q.Course, q.File))
		body, _, err := site.canvasGet(ctx, token, target)
		if err != nil {
			return nil, err
		}
		var meta struct {
			ID      int    `json:"id"`
			Name    string `json:"filename"`
			Display string `json:"display_name"`
			Type    string `json:"content-type"`
			Size    int64  `json:"size"`
			URL     string `json:"url"`
			Locked  *bool  `json:"locked_for_user"`
			Hidden  *bool  `json:"hidden_for_user"`
		}
		if json.Unmarshal(body, &meta) != nil || meta.ID != q.File || meta.Locked == nil || meta.Hidden == nil {
			return nil, core.NewFailure(core.ErrResponse)
		}
		// Canvas can hide a file from the directory while allowing access by link.
		if *meta.Locked || (*meta.Hidden && q.Assignment == nil) {
			return nil, core.NewFailure(core.ErrDenied)
		}
		if meta.Size <= 0 {
			return nil, core.NewFailure(core.ErrResponse)
		}
		if meta.Size > maxCanvasDocument {
			return nil, &core.Failure{Code: core.ErrTooLarge, Message: "课件超过 100 MiB，请在 Canvas 原站下载。"}
		}
		ext := canvasDocumentType(meta.Name, meta.Display, meta.Type)
		if ext == "" {
			return nil, &core.Failure{Code: core.ErrInvalidData, Message: "仅支持 PDF、PPTX、DOCX 和 XLSX 课件，其他格式请在 Canvas 原站查看。"}
		}
		link := canvasDownloadURL(meta.URL, q)
		if link == "" {
			return nil, core.NewFailure(core.ErrResponse)
		}
		reqCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		stream, err := canvasDocumentStream(reqCtx, client, link, token)
		if err != nil {
			return nil, err
		}
		defer stream.Body.Close()
		if stream.ContentLength >= 0 && stream.ContentLength != meta.Size {
			return nil, &core.Failure{Code: core.ErrInvalidData, Message: "课件大小与 Canvas 记录不符，未保存文件。"}
		}
		dir, err := c.Store.DownloadDir()
		if err != nil {
			return nil, err
		}
		f, err := os.CreateTemp(dir, ".canvas-*.part")
		if err != nil {
			return nil, core.NewFailure(core.ErrDownload)
		}
		pending = f.Name()
		n, copyErr := io.Copy(f, io.LimitReader(stream.Body, meta.Size+1))
		valid := copyErr == nil && n == meta.Size && account.DocumentExtension(f, n) == ext
		closeErr := f.Close()
		if reqCtx.Err() != nil {
			return nil, core.NewFailure(core.ErrInterrupted)
		}
		if copyErr != nil || closeErr != nil {
			return nil, core.NewFailure(core.ErrDownload)
		}
		if !valid {
			return nil, &core.Failure{Code: core.ErrInvalidData, Message: "课件大小或格式与 Canvas 记录不符，未保存文件。"}
		}
		// Never use a remote filename or a signed URL as a local filename.
		name := account.LocalAttachmentFilename(fmt.Sprintf("canvas-%d-%d%s", q.Course, q.File, ext))
		return &CanvasDownload{Course: q.Course, File: q.File, Path: filepath.Join(dir, name), Bytes: n}, nil
	})
	if err != nil {
		return nil, "", err
	}
	if ctx.Err() != nil {
		return nil, "", core.NewFailure(core.ErrInterrupted)
	}
	if pending == "" || os.Link(pending, out.Path) != nil {
		return nil, "", core.NewFailure(core.ErrDownload)
	}
	return out, fmt.Sprintf("课件已保存  %s（%d 字节）。请仅用于获准的课程学习。", out.Path, out.Bytes), nil
}

// Canvas sends the browser to SJTU object storage. Build a fresh second
// request, without Authorization, Cookie or Referer, and refuse further hops.
func canvasDocumentStream(ctx context.Context, client *http.Client, link, token string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, core.NewFailure(core.ErrResponse)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, core.NewFailure(core.ErrInterrupted)
		}
		return nil, core.NewFailure(core.ErrNetwork)
	}
	_ = resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
	case http.StatusForbidden, http.StatusUnauthorized:
		return nil, core.NewFailure(core.ErrDenied)
	case http.StatusNotFound:
		return nil, core.NewFailure(core.ErrNotFound)
	case http.StatusTooManyRequests:
		return nil, core.NewFailure(core.ErrRateLimit)
	default:
		return nil, core.NewFailure(core.ErrResponse)
	}
	dest, err := url.Parse(resp.Header.Get("Location"))
	if err != nil || dest.Scheme != "https" || dest.Host != "s3.jcloud.sjtu.edu.cn" || dest.User != nil || dest.Fragment != "" || dest.Path == "" || dest.Query().Get("X-Amz-Signature") == "" {
		return nil, core.NewFailure(core.ErrResponse)
	}
	req, err = http.NewRequestWithContext(ctx, http.MethodGet, dest.String(), nil)
	if err != nil {
		return nil, core.NewFailure(core.ErrResponse)
	}
	req.Header.Set("Accept-Encoding", "identity")
	resp, err = client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, core.NewFailure(core.ErrInterrupted)
		}
		return nil, core.NewFailure(core.ErrNetwork)
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		switch resp.StatusCode {
		case http.StatusForbidden, http.StatusUnauthorized:
			return nil, &core.Failure{Code: core.ErrDenied, Message: "课件存储站拒绝访问，请重新获取课件或在 Canvas 原站查看。"}
		case http.StatusNotFound:
			return nil, core.NewFailure(core.ErrNotFound)
		case http.StatusTooManyRequests:
			return nil, core.NewFailure(core.ErrRateLimit)
		default:
			return nil, &core.Failure{Code: core.ErrResponse, Message: "课件存储站返回异常，请稍后重试或在 Canvas 原站下载。"}
		}
	}
	return resp, nil
}
