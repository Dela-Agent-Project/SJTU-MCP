package canvas

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
)

type CanvasVideoView struct {
	View        int      `json:"view"`
	DurationSec *float64 `json:"durationSec,omitempty"`
}

type CanvasVideoViews struct {
	CourseID    int               `json:"courseId"`
	RecordingID int               `json:"recordingId"`
	Items       []CanvasVideoView `json:"items"`
}

type rawVideoStream struct {
	Number   int      `json:"viewNum"`
	Duration *float64 `json:"vodTime"`
	URL      string   `json:"url"`
}

func (c *Client) ListCanvasVideoViews(ctx context.Context, q CanvasVideoQuery) (*CanvasVideoViews, string, error) {
	out, err := withRecording(ctx, c, q, func(jwt string) (*CanvasVideoViews, error) {
		var resp struct {
			List []rawVideoStream `json:"courseVodViewList"`
		}
		if err := c.videoGet(ctx, jwt, "v1/course_vod_urls_new", url.Values{"courseId": {strconv.Itoa(q.Recording)}}, &resp); err != nil {
			return nil, err
		}
		if len(resp.List) == 0 {
			return nil, core.NewFailure(core.ErrNotFound)
		}
		items := make([]CanvasVideoView, 0, len(resp.List))
		for _, v := range resp.List {
			u, err := url.Parse(v.URL)
			if err != nil || u.Scheme != "https" || u.User != nil || !strings.HasSuffix(strings.ToLower(u.Path), ".mp4") || v.Number <= 0 {
				return nil, core.NewFailure(core.ErrResponse)
			}
			host := strings.ToLower(u.Hostname())
			port := u.Port()
			if (host != "live.sjtu.edu.cn" && host != "videos.sjtu.edu.cn") || (port != "" && port != "443") {
				return nil, core.NewFailure(core.ErrResponse)
			}
			// Never expose signed video URLs.
			items = append(items, CanvasVideoView{View: v.Number, DurationSec: v.Duration})
		}
		return &CanvasVideoViews{CourseID: q.Course, RecordingID: q.Recording, Items: items}, nil
	})
	if err != nil {
		return nil, "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "录播 %d  可用机位（共 %d 个）", out.RecordingID, len(out.Items))
	for _, v := range out.Items {
		line := fmt.Sprintf("机位 %d", v.View)
		if v.DurationSec != nil && *v.DurationSec >= 0 {
			line += "  时长 " + videoTimestamp(int(*v.DurationSec))
		}
		b.WriteString("\n" + line)
	}
	return out, b.String(), nil
}

type CanvasSubtitleExportQuery struct {
	Course      int   `json:"course" jsonschema:"Canvas 课程编号。"`
	Recordings  []int `json:"recordings" jsonschema:"本课程的录播编号列表，每次 1 至 50 场。"`
	ConfirmSave bool  `json:"confirmSave" jsonschema:"须先取得用户本次确认。字幕将明文保存在本机。"`
}

type CanvasBatchResult struct {
	Files   []string `json:"files"`
	Skipped []int    `json:"skipped"`
	Failed  []int    `json:"failed"`
}

func newCanvasBatchResult() *CanvasBatchResult {
	return &CanvasBatchResult{Files: []string{}, Skipped: []int{}, Failed: []int{}}
}

func formatCanvasBatch(title string, r *CanvasBatchResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s：已保存 %d 个，跳过 %d 个，失败 %d 个。", title, len(r.Files), len(r.Skipped), len(r.Failed))
	for _, p := range r.Files {
		b.WriteString("\n已保存  " + p)
	}
	if len(r.Skipped) > 0 {
		b.WriteString("\n跳过编号：" + joinIDs(r.Skipped))
	}
	if len(r.Failed) > 0 {
		b.WriteString("\n失败编号：" + joinIDs(r.Failed))
	}
	return b.String()
}

func joinIDs(ids []int) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.Itoa(id)
	}
	return strings.Join(parts, ", ")
}

func (c *Client) ExportCanvasSubtitles(ctx context.Context, q CanvasSubtitleExportQuery) (*CanvasBatchResult, string, error) {
	if q.Course <= 0 || len(q.Recordings) == 0 || len(q.Recordings) > 50 || slices.Min(q.Recordings) <= 0 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	if !q.ConfirmSave {
		return nil, "", &core.Failure{Code: core.ErrUsage, Message: "字幕文件将明文保存到本机。请先征得本次确认，再传 confirmSave=true（命令行加 --confirm-save）。"}
	}
	out, err := core.WithCredential(ctx, c.Store, core.ServiceCanvas, core.ValidateToken, func(token, _ string) (*CanvasBatchResult, error) {
		jwt, err := c.launchVideo(ctx, token, q.Course)
		if err != nil {
			return nil, err
		}
		videos, err := c.courseVideos(ctx, jwt, q.Course)
		if err != nil {
			return nil, err
		}
		valid := make(map[int]CanvasVideo, len(videos.Items))
		for _, v := range videos.Items {
			valid[v.ID] = v
		}
		res := newCanvasBatchResult()
		seen := make(map[int]bool, len(q.Recordings))
		for _, id := range q.Recordings {
			if seen[id] {
				continue
			}
			seen[id] = true
			v, ok := valid[id]
			if !ok {
				res.Failed = append(res.Failed, id)
				continue
			}
			cues, err := c.videoTranscript(ctx, jwt, id)
			if err != nil {
				if ctx.Err() != nil || core.IsFailureCode(err, core.ErrInterrupted) || core.IsFailureCode(err, core.ErrRateLimit) || core.IsFailureCode(err, core.ErrExpired) || core.IsFailureCode(err, core.ErrDenied) {
					return nil, err
				}
				res.Failed = append(res.Failed, id)
				continue
			}
			var b strings.Builder
			fmt.Fprintf(&b, "%s · %s · %d\n\n", videos.CourseName, v.BeginTime, id)
			hasText := false
			for _, cue := range cues {
				text := videoText(cue.Text, 2000)
				if text == "" {
					continue
				}
				hasText = true
				fmt.Fprintf(&b, "[%s] %s\n", cue.span().TimeLabel, text)
			}
			if !hasText {
				res.Skipped = append(res.Skipped, id)
				continue
			}
			name := account.LocalAttachmentFilename(fmt.Sprintf("canvas-%d-%d.txt", q.Course, id))
			path, err := c.SaveDownload(ctx, name, []byte(b.String()))
			if err != nil {
				return nil, err
			}
			res.Files = append(res.Files, path)
		}
		return res, nil
	})
	if err != nil {
		return nil, "", err
	}
	return out, formatCanvasBatch(fmt.Sprintf("课程 %d 字幕导出完成", q.Course), out), nil
}
