package canvas

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
)

const maxCanvasCourseFile int64 = 1 << 30

type CanvasCourseDownloadQuery struct {
	Course      int  `json:"course" jsonschema:"Canvas 课程编号。"`
	ConfirmSave bool `json:"confirmSave" jsonschema:"须先取得用户本次确认。课件将明文保存在本机，且 Canvas 可能记录查看进度。"`
}

type rawCourseFile struct {
	ID      int    `json:"id"`
	Folder  int    `json:"folder_id"`
	Name    string `json:"display_name"`
	URL     string `json:"url"`
	Updated string `json:"updated_at"`
	Size    *int64 `json:"size"`
	Locked  *bool  `json:"locked_for_user"`
	Hidden  *bool  `json:"hidden_for_user"`
}

func withinDir(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) && !filepath.IsAbs(rel)
}

func resolveCourseSubdir(realDir string, course int, fullName string) (string, error) {
	subdir := filepath.Join(realDir, fmt.Sprintf("course-%d", course))
	for _, part := range strings.Split(fullName, "/") {
		if part == "" {
			continue
		}
		if part == "." || part == ".." {
			return "", core.NewFailure(core.ErrInvalidData)
		}
		cleaned := account.SanitizeAttachmentName(part, "folder")
		if cleaned == "." || cleaned == ".." || strings.ContainsAny(cleaned, `/\:`) {
			return "", core.NewFailure(core.ErrInvalidData)
		}
		subdir = filepath.Join(subdir, cleaned)
	}
	if !withinDir(realDir, subdir) {
		return "", core.NewFailure(core.ErrDownload)
	}
	if err := os.MkdirAll(subdir, 0o700); err != nil {
		return "", core.NewFailure(core.ErrDownload)
	}
	// Resolve symlinks and verify containment rather than comparing raw paths,
	// so OS aliases like /var -> /private/var on macOS continue to work.
	realSub, err := filepath.EvalSymlinks(subdir)
	if err != nil || !withinDir(realDir, realSub) {
		return "", core.NewFailure(core.ErrDownload)
	}
	return realSub, nil
}

func downloadOneCourseFile(ctx context.Context, client *http.Client, token, link, realSub, name string, size int64) (*account.SavedFile, error) {
	callCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	stream, err := canvasDocumentStream(callCtx, client, link, token)
	if err != nil {
		return nil, err
	}
	defer stream.Body.Close()
	return account.SaveStream(callCtx, realSub, name, stream.Body, size, maxCanvasCourseFile)
}

func (c *Client) DownloadCanvasCourse(ctx context.Context, q CanvasCourseDownloadQuery) (*CanvasBatchResult, string, error) {
	if q.Course <= 0 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	if !q.ConfirmSave {
		return nil, "", &core.Failure{Code: core.ErrUsage, Message: "Canvas 可能记录查看进度，整课课件将明文保存到本机。请先征得本次确认，再传 confirmSave=true（命令行加 --confirm-save）。"}
	}
	out, err := core.WithCredential(ctx, c.Store, core.ServiceCanvas, core.ValidateToken, func(token, login string) (*CanvasBatchResult, error) {
		dir, err := c.Store.DownloadDir()
		if err != nil {
			return nil, err
		}
		realDir, err := filepath.EvalSymlinks(dir)
		if err != nil {
			return nil, core.NewFailure(core.ErrDownload)
		}
		// Preserve the transport, never a cookie jar or implicit redirects.
		client := core.NewManualHTTPClient()
		client.Transport = c.HTTPClient().Transport
		site := &Client{Session: account.Session{HTTP: client}}

		base := fmt.Sprintf("courses/%d/", q.Course)
		folders := map[int]string{}
		type rawFolder struct {
			ID       int    `json:"id"`
			FullName string `json:"full_name"`
		}
		if err := walkCanvas(ctx, site, token, base+"folders", func(f rawFolder) (bool, error) {
			if f.ID > 0 {
				folders[f.ID] = f.FullName
			}
			return true, nil
		}); err != nil {
			return nil, err
		}

		res := newCanvasBatchResult()
		err = walkCanvas(ctx, site, token, base+"files", func(f rawCourseFile) (bool, error) {
			if f.ID <= 0 || f.Hidden == nil || f.Locked == nil {
				return false, core.NewFailure(core.ErrResponse)
			}
			if *f.Hidden || *f.Locked {
				res.Skipped = append(res.Skipped, f.ID)
				return true, nil
			}
			link := canvasDownloadURL(f.URL, CanvasDownloadQuery{Course: q.Course, File: f.ID})
			if link == "" || f.Size == nil || *f.Size < 0 || *f.Size > maxCanvasCourseFile {
				res.Failed = append(res.Failed, f.ID)
				return true, nil
			}
			realSub, err := resolveCourseSubdir(realDir, q.Course, folders[f.Folder])
			if err != nil {
				if core.IsFailureCode(err, core.ErrInvalidData) {
					res.Failed = append(res.Failed, f.ID)
					return true, nil
				}
				return false, err
			}
			baseName := account.SanitizeAttachmentName(f.Name, "file")
			name := account.LocalAttachmentFilename(baseName)
			if f.Updated != "" {
				version := sha256.Sum256([]byte(login + ":" + f.Updated))
				name = fmt.Sprintf("%d-%x-%s", f.ID, version[:6], account.SafeAttachmentBase(baseName))
				if st, err := os.Lstat(filepath.Join(realSub, name)); err == nil && st.Mode().IsRegular() && st.Size() == *f.Size {
					res.Skipped = append(res.Skipped, f.ID)
					return true, nil
				}
			}
			saved, err := downloadOneCourseFile(ctx, client, token, link, realSub, name, *f.Size)
			if err != nil {
				if ctx.Err() != nil || core.IsFailureCode(err, core.ErrInterrupted) || core.IsFailureCode(err, core.ErrRateLimit) || core.IsFailureCode(err, core.ErrExpired) {
					return false, err
				}
				res.Failed = append(res.Failed, f.ID)
				return true, nil
			}
			res.Files = append(res.Files, saved.Path)
			return true, nil
		})
		if err != nil {
			return nil, err
		}
		return res, nil
	})
	if err != nil {
		return nil, "", err
	}
	return out, formatCanvasBatch(fmt.Sprintf("课程 %d 课件下载完成", q.Course), out), nil
}
