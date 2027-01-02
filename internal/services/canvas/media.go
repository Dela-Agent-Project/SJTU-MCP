package canvas

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
)

type View struct {
	Number   int      `json:"view"`
	Duration *float64 `json:"duration,omitempty"`
}

type Views struct {
	Items []View `json:"items"`
}

type stream struct {
	Number   int      `json:"viewNum"`
	Duration *float64 `json:"vodTime"`
	URL      string   `json:"url"`
}

func (c *Client) streams(ctx context.Context, jwt string, id int) ([]stream, error) {
	var resp struct {
		List []stream `json:"courseVodViewList"`
	}
	if e := c.videoGet(ctx, jwt, "v1/course_vod_urls_new", url.Values{"courseId": {strconv.Itoa(id)}}, &resp); e != nil {
		return nil, e
	}
	for _, v := range resp.List {
		u, e := url.Parse(v.URL)
		if e != nil || u.Scheme != "https" || (u.Host != "live.sjtu.edu.cn" && u.Host != "videos.sjtu.edu.cn") || u.User != nil || !strings.HasSuffix(strings.ToLower(u.Path), ".mp4") || v.Number <= 0 {
			return nil, core.NewFailure(core.ErrResponse)
		}
	}
	if len(resp.List) == 0 {
		return nil, core.NewFailure(core.ErrNotFound)
	}
	return resp.List, nil
}

func (c *Client) Views(ctx context.Context, q CanvasVideoQuery) (*Views, string, error) {
	return account.Result(withRecording(ctx, c, q, func(jwt string) (*Views, error) {
		streams, e := c.streams(ctx, jwt, q.Recording)
		if e != nil {
			return nil, e
		}
		out := &Views{}
		for _, v := range streams {
			out.Items = append(out.Items, View{v.Number, v.Duration})
		}
		return out, nil
	}))
}

type VideoDownload struct {
	CanvasVideoQuery
	View        int  `json:"view" jsonschema:"机位编号，先查 list_canvas_video_views。"`
	ConfirmSave bool `json:"confirmSave"`
}

func (c *Client) DownloadVideo(ctx context.Context, q VideoDownload) (*account.Saved, string, error) {
	if !q.ConfirmSave || q.View <= 0 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	return account.Result(withRecording(ctx, c, q.CanvasVideoQuery, func(jwt string) (*account.Saved, error) {
		streams, e := c.streams(ctx, jwt, q.Recording)
		if e != nil {
			return nil, e
		}
		for _, v := range streams {
			if v.Number != q.View {
				continue
			}
			r, e := c.Send(ctx, "GET", v.URL, nil, nil)
			if e != nil {
				return nil, e
			}
			defer r.Body.Close()
			if r.StatusCode != 200 || strings.Contains(r.Header.Get("Content-Type"), "text/") {
				return nil, core.NewFailure(core.ErrResponse)
			}
			dir, e := c.Store.DownloadDir()
			if e != nil {
				return nil, e
			}
			name := account.LocalAttachmentFilename(fmt.Sprintf("canvas-%d-%d-view%d.mp4", q.Course, q.Recording, v.Number))
			return account.SaveStream(ctx, dir, name, r.Body, r.ContentLength, 16<<30)
		}
		return nil, core.NewFailure(core.ErrNotFound)
	}))
}

type ExportQuery struct {
	Course      int   `json:"course"`
	Recordings  []int `json:"recordings" jsonschema:"本课程的录播编号列表。"`
	ConfirmSave bool  `json:"confirmSave"`
}

type Batch struct {
	Files   []string `json:"files"`
	Failed  []int    `json:"failed"`
	Skipped []int    `json:"skipped"`
}

func newBatch() *Batch { return &Batch{[]string{}, []int{}, []int{}} }
func (c *Client) ExportSubtitles(ctx context.Context, q ExportQuery) (*Batch, string, error) {
	if q.Course <= 0 || len(q.Recordings) == 0 || !q.ConfirmSave || slices.Min(q.Recordings) <= 0 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	return canvasResult(ctx, c, func(token, _ string) (*Batch, error) {
		jwt, e := c.launchVideo(ctx, token, q.Course)
		if e != nil {
			return nil, e
		}
		videos, e := c.courseVideos(ctx, jwt, q.Course)
		if e != nil {
			return nil, e
		}
		valid := map[int]CanvasVideo{}
		for _, v := range videos.Items {
			valid[v.ID] = v
		}
		out := newBatch()
		seen := map[int]bool{}
		for _, id := range q.Recordings {
			if seen[id] {
				continue
			}
			seen[id] = true
			v, ok := valid[id]
			if !ok {
				out.Failed = append(out.Failed, id)
				continue
			}
			cues, e := c.transcript(ctx, jwt, id)
			if e != nil {
				if ctx.Err() != nil || core.IsFailureCode(e, core.ErrRateLimit) {
					return nil, e
				}
				out.Failed = append(out.Failed, id)
				continue
			}
			if len(cues) == 0 {
				out.Skipped = append(out.Skipped, id)
				continue
			}
			var b strings.Builder
			fmt.Fprintf(&b, "%s · %s · %d\n\n", videos.CourseName, v.BeginTime, id)
			for _, cue := range cues {
				fmt.Fprintf(&b, "[%s] %s\n", cue.span().TimeLabel, videoText(cue.Text, len(cue.Text)+1))
			}
			name := account.LocalAttachmentFilename(fmt.Sprintf("canvas-%d-%d.txt", q.Course, id))
			path, e := c.SaveDownload(ctx, name, []byte(b.String()))
			if e != nil {
				return nil, e
			}
			out.Files = append(out.Files, path)
		}
		return out, nil
	})
}
