package canvas

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

type SaveCourse struct {
	Course      int  `json:"course"`
	ConfirmSave bool `json:"confirmSave"`
}

type courseFile struct {
	ID      int
	Folder  int    `json:"folder_id"`
	Name    string `json:"display_name"`
	URL     string
	Updated string `json:"updated_at"`
	Size    *int64
	Locked  *bool `json:"locked_for_user"`
	Hidden  *bool `json:"hidden_for_user"`
}

func (c *Client) DownloadCourse(ctx context.Context, q SaveCourse) (*Batch, string, error) {
	if q.Course <= 0 || !q.ConfirmSave {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	return canvasResult(ctx, c, func(token, login string) (*Batch, error) {
		dir, e := c.Store.DownloadDir()
		if e != nil {
			return nil, e
		}
		base := fmt.Sprintf("courses/%d/", q.Course)
		folders := map[int]string{}
		type folder struct {
			ID       int
			FullName string `json:"full_name"`
		}
		e = walkCanvas(ctx, c, token, base+"folders", func(f folder) (bool, error) {
			folders[f.ID] = f.FullName
			return true, nil
		})
		if e != nil {
			return nil, e
		}
		out := newBatch()
		client := core.NewManualHTTPClient()
		client.Transport = c.HTTPClient().Transport
		e = walkCanvas(ctx, c, token, base+"files", func(f courseFile) (bool, error) {
			if f.ID <= 0 || f.Hidden == nil || f.Locked == nil {
				return false, core.NewFailure(core.ErrResponse)
			}
			if *f.Hidden || *f.Locked {
				out.Skipped = append(out.Skipped, f.ID)
				return true, nil
			}
			link := canvasDownloadURL(f.URL, CanvasDownloadQuery{Course: q.Course, File: f.ID})
			if link == "" || f.Size == nil || *f.Size < 0 || *f.Size > 1<<30 {
				out.Failed = append(out.Failed, f.ID)
				return true, nil
			}
			subdir := filepath.Join(dir, fmt.Sprintf("course-%d", q.Course))
			for _, part := range strings.Split(folders[f.Folder], "/") {
				if part != "" {
					subdir = filepath.Join(subdir, account.SanitizeAttachmentName(part, "folder"))
				}
			}
			if os.MkdirAll(subdir, 0700) != nil {
				return false, core.NewFailure(core.ErrDownload)
			}
			real, err := filepath.EvalSymlinks(subdir)
			if err != nil || real != subdir {
				return false, core.NewFailure(core.ErrDownload)
			}
			baseName := account.SanitizeAttachmentName(f.Name, "file")
			name := account.LocalAttachmentFilename(baseName)
			if f.Updated != "" {
				version := sha256.Sum256([]byte(login + ":" + f.Updated))
				name = fmt.Sprintf("%d-%x-%s", f.ID, version[:6], account.SafeAttachmentBase(baseName))
				if st, e := os.Lstat(filepath.Join(subdir, name)); e == nil && st.Mode().IsRegular() && st.Size() == *f.Size {
					out.Skipped = append(out.Skipped, f.ID)
					return true, nil
				}
			}
			call, cancel := context.WithTimeout(ctx, 5*time.Minute)
			defer cancel()
			stream, err := canvasDocumentStream(call, client, link, token)
			if err != nil {
				if ctx.Err() != nil || core.IsFailureCode(err, core.ErrRateLimit) {
					return false, err
				}
				out.Failed = append(out.Failed, f.ID)
				return true, nil
			}
			defer stream.Body.Close()
			saved, err := account.SaveStream(call, subdir, name, stream.Body, *f.Size, 1<<30)
			if err != nil {
				out.Failed = append(out.Failed, f.ID)
			} else {
				out.Files = append(out.Files, saved.Path)
			}
			return true, nil
		})
		return out, e
	})
}

type IndexItem struct {
	Course     int    `json:"course"`
	CourseName string `json:"courseName"`
	Kind       string `json:"kind"`
	ID         int    `json:"id"`
	Title      string `json:"title"`
	Slug       string `json:"slug,omitempty"`
}

type Index struct {
	Updated string      `json:"updated"`
	Items   []IndexItem `json:"items"`
}

type Search struct {
	Query string `json:"query"`
	Limit int    `json:"limit,omitempty"`
}

type Indexed struct {
	Unavailable []string `json:"unavailable,omitempty"`
	Count       int      `json:"count"`
}

func (c *Client) indexPath(login string) (string, error) {
	home, e := c.Store.DataHome()
	if e != nil {
		return "", e
	}
	return filepath.Join(home, fmt.Sprintf("canvas-index-%x", sha256.Sum256([]byte(login)))), nil
}

func (c *Client) IndexCourse(ctx context.Context, q SaveCourse) (*Indexed, string, error) {
	if q.Course <= 0 || !q.ConfirmSave {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	return canvasResult(ctx, c, func(token, login string) (*Indexed, error) {
		course, e := c.canvasCourse(ctx, token, q.Course, false)
		if e != nil {
			return nil, e
		}
		index := Index{Updated: c.Time().UTC().Format(time.RFC3339), Items: []IndexItem{}}
		type record struct {
			ID          int
			Name, Title string
			Display     string `json:"display_name"`
			Hidden      bool   `json:"hidden_for_user"`
			PageID      int    `json:"page_id"`
			Slug        string `json:"url"`
		}
		var unavailable []string
		for _, source := range []struct{ kind, path string }{{"file", "files"}, {"assignment", "assignments"}, {"discussion", "discussion_topics?exclude_announcements=true"}, {"announcement", "discussion_topics?only_announcements=true"}, {"page", "pages"}} {
			e := walkCanvas(ctx, c, token, fmt.Sprintf("courses/%d/%s", q.Course, source.path), func(r record) (bool, error) {
				if r.Hidden {
					return true, nil
				}
				title := r.Title
				slug := ""
				switch source.kind {
				case "page":
					r.ID = r.PageID
					if validCanvasSlug(r.Slug) {
						slug = r.Slug
					}
				case "file":
					title = r.Display
				case "assignment":
					title = r.Name
				}
				if r.ID > 0 && title != "" {
					index.Items = append(index.Items, IndexItem{q.Course, course.Name, source.kind, r.ID, title, slug})
				}
				return true, nil
			})
			if core.IsFailureCode(e, core.ErrDenied) || core.IsFailureCode(e, core.ErrNotFound) {
				unavailable = append(unavailable, source.kind)
				continue
			}
			if e != nil {
				return nil, e
			}
		}
		dir, e := c.indexPath(login)
		if e != nil {
			return nil, e
		}
		if os.MkdirAll(dir, 0700) != nil {
			return nil, core.NewFailure(core.ErrStorage)
		}
		tmp, e := os.CreateTemp(dir, ".index-*")
		if e != nil {
			return nil, core.NewFailure(core.ErrStorage)
		}
		defer os.Remove(tmp.Name())
		e = json.NewEncoder(tmp).Encode(index)
		if tmp.Close() != nil || e != nil || os.Rename(tmp.Name(), filepath.Join(dir, fmt.Sprintf("%d.json", q.Course))) != nil {
			return nil, core.NewFailure(core.ErrStorage)
		}
		return &Indexed{Count: len(index.Items), Unavailable: unavailable}, nil
	})
}

func (c *Client) Search(ctx context.Context, q Search) (*Index, string, error) {
	if q.Limit == 0 {
		q.Limit = 30
	}
	if q.Limit < 1 || q.Limit > 200 || strings.TrimSpace(q.Query) == "" {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	return canvasResult(ctx, c, func(_, login string) (*Index, error) {
		dir, e := c.indexPath(login)
		if e != nil {
			return nil, e
		}
		files, e := os.ReadDir(dir)
		if e != nil && !os.IsNotExist(e) {
			return nil, core.NewFailure(core.ErrStorage)
		}
		out := &Index{Items: []IndexItem{}}
		for _, file := range files {
			if !file.Type().IsRegular() || !strings.HasSuffix(file.Name(), ".json") {
				continue
			}
			b, e := os.ReadFile(filepath.Join(dir, file.Name()))
			var index Index
			if e != nil || json.Unmarshal(b, &index) != nil {
				return nil, core.NewFailure(core.ErrStorage)
			}
			for _, item := range index.Items {
				if canvasTextMatches(item.CourseName+" "+item.Title, shared.NormalizeSearch(q.Query)) {
					out.Updated = max(out.Updated, index.Updated)
					out.Items = append(out.Items, item)
					if len(out.Items) == q.Limit {
						return out, nil
					}
				}
			}
		}
		return out, nil
	})
}
