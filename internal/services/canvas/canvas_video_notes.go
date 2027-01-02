package canvas

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

type CanvasVideoSubtitlesQuery struct {
	CanvasVideoQuery
	Query    string `json:"query,omitempty" jsonschema:"在本机按关键词筛选字幕。"`
	StartSec *int   `json:"startSec,omitempty" jsonschema:"最早秒数，保留与指定时间范围重叠的字幕。"`
	EndSec   *int   `json:"endSec,omitempty" jsonschema:"最晚秒数，包含该秒。"`
	Page     int    `json:"page,omitempty" jsonschema:"从 1 开始的页码。"`
	Limit    int    `json:"limit,omitempty" jsonschema:"每页 1 至 100 段，默认 40 段。"`
}

type CanvasVideoSpan struct {
	StartSec  int    `json:"startSec"`
	EndSec    int    `json:"endSec"`
	TimeLabel string `json:"timeLabel"`
}

type CanvasSubtitleSegment struct {
	CanvasVideoSpan
	Text string `json:"text"`
}

type CanvasVideoSubtitles struct {
	CourseID    int                     `json:"courseId"`
	RecordingID int                     `json:"recordingId"`
	Total       int                     `json:"total"`
	Page        int                     `json:"page"`
	NextPage    *int                    `json:"nextPage,omitempty"`
	Note        string                  `json:"note"`
	Items       []CanvasSubtitleSegment `json:"items"`
}

func videoTimestamp(s int) string {
	if s >= 3600 {
		return fmt.Sprintf("%02d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%02d:%02d", s/60, s%60)
}

type videoMillis struct {
	Start int `json:"bg"`
	End   int `json:"ed"`
}

func (m videoMillis) span() CanvasVideoSpan {
	start, end := m.Start/1000, m.End/1000
	return CanvasVideoSpan{StartSec: start, EndSec: end, TimeLabel: videoTimestamp(start) + "-" + videoTimestamp(end)}
}

type videoCue struct {
	videoMillis
	Text string `json:"res"`
}

func (c *Client) videoTranscript(ctx context.Context, jwt string, recording int) ([]videoCue, error) {
	var transcript struct {
		After  []videoCue `json:"afterAssemblyList"`
		Before []videoCue `json:"beforeAssemblyList"`
	}
	endpoint := fmt.Sprintf("v1/course/ai/translate/%d", recording)
	if err := c.videoGet(ctx, jwt, endpoint, url.Values{"useOriginal": {"false"}}, &transcript); err != nil {
		return nil, err
	}
	cues := transcript.After
	if len(cues) == 0 {
		cues = transcript.Before
	}
	for _, seg := range cues {
		if seg.Start < 0 || seg.End < seg.Start {
			return nil, core.NewFailure(core.ErrResponse)
		}
	}
	return cues, nil
}

func (c *Client) GetCanvasVideoSubtitles(ctx context.Context, q CanvasVideoSubtitlesQuery) (*CanvasVideoSubtitles, string, error) {
	page, needle, err := shared.PageFilter(q.Query, q.Page)
	limit, limitErr := shared.ValidateLimit(q.Limit, 40, 100)
	if err != nil || limitErr != nil || q.StartSec != nil && *q.StartSec < 0 || q.EndSec != nil && (*q.EndSec < 0 || q.StartSec != nil && *q.EndSec < *q.StartSec) {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	out, err := withRecording(ctx, c, q.CanvasVideoQuery, func(jwt string) (*CanvasVideoSubtitles, error) {
		cues, err := c.videoTranscript(ctx, jwt, q.Recording)
		if err != nil {
			return nil, err
		}
		result := &CanvasVideoSubtitles{CourseID: q.Course, RecordingID: q.Recording, Page: page, Items: []CanvasSubtitleSegment{}, Note: "字幕由课堂视频平台机器转写，专业术语与同音字请结合课件核对。"}
		if len(cues) == 0 {
			result.Note = "该场录播暂无可用的机器转写字幕。"
		}
		for _, seg := range cues {
			if q.StartSec != nil && seg.End/1000 < *q.StartSec || q.EndSec != nil && seg.Start/1000 > *q.EndSec {
				continue
			}
			text := videoText(seg.Text, 2000)
			if text == "" || !canvasTextMatches(text, needle) {
				continue
			}
			result.Items = append(result.Items, CanvasSubtitleSegment{CanvasVideoSpan: seg.span(), Text: text})
		}
		result.Total = len(result.Items)
		result.Items, result.NextPage = videoPage(result.Items, page, limit)
		return result, nil
	})
	if err != nil {
		return nil, "", err
	}
	header := fmt.Sprintf("录播 %d  机器转写字幕（匹配 %d 段）\n%s", q.Recording, out.Total, out.Note)
	if out.Total == 0 {
		return out, header, nil
	}
	return out, header + "\n" + shared.FormatRows(out.Items, out.NextPage, func(s CanvasSubtitleSegment) string { return "[" + s.TimeLabel + "] " + s.Text }), nil
}

type CanvasVideoSegment struct {
	CanvasVideoSpan
	Overview string `json:"overview"`
	Content  string `json:"content,omitempty"`
}

type CanvasVideoSummary struct {
	CourseID    int                  `json:"courseId"`
	RecordingID int                  `json:"recordingId"`
	Segments    []CanvasVideoSegment `json:"segments"`
	Outline     []string             `json:"outline"`
	Note        string               `json:"note"`
}

type videoTopic struct {
	Label      string `json:"label"`
	TimeRanges []struct {
		Start int `json:"start"`
	} `json:"timeRanges"`
	Children []videoTopic `json:"children"`
}

func (s *CanvasVideoSummary) addTopics(topics []videoTopic, depth int) {
	if depth > 6 {
		return
	}
	for _, topic := range topics {
		if len(s.Outline) >= 120 {
			return
		}
		if label := videoText(topic.Label, 500); label != "" {
			if len(topic.TimeRanges) > 0 && topic.TimeRanges[0].Start >= 0 {
				label = "[" + videoTimestamp(topic.TimeRanges[0].Start) + "] " + label
			}
			s.Outline = append(s.Outline, strings.Repeat("  ", depth)+"- "+label)
		}
		s.addTopics(topic.Children, depth+1)
	}
}

func (c *Client) GetCanvasVideoSummary(ctx context.Context, q CanvasVideoQuery) (*CanvasVideoSummary, string, error) {
	out, err := withRecording(ctx, c, q, func(jwt string) (*CanvasVideoSummary, error) {
		var skim struct {
			Segments []struct {
				videoMillis
				Overview string `json:"overview"`
				Content  string `json:"content"`
			} `json:"documentSkims"`
		}
		var summary struct {
			Map struct {
				Nodes []videoTopic `json:"nodes"`
			} `json:"mindmap"`
		}
		result := &CanvasVideoSummary{CourseID: q.Course, RecordingID: q.Recording, Segments: []CanvasVideoSegment{}, Outline: []string{}, Note: "总结由课堂视频平台异步生成，请结合原视频和课件核对。"}
		skimErr := c.videoGet(ctx, jwt, fmt.Sprintf("v1/course/ai/summary/search/%d", q.Recording), nil, &skim)
		if core.IsFailureCode(skimErr, core.ErrDenied) || core.IsFailureCode(skimErr, core.ErrInterrupted) || core.IsFailureCode(skimErr, core.ErrRateLimit) {
			return nil, skimErr
		}
		outlineErr := c.videoGet(ctx, jwt, fmt.Sprintf("v1/course/ai/textSummary/%d", q.Recording), nil, &summary)
		if skimErr == nil {
			for _, seg := range skim.Segments[:min(len(skim.Segments), 50)] {
				if seg.Start < 0 || seg.End < seg.Start {
					return nil, core.NewFailure(core.ErrResponse)
				}
				overview, content := videoText(seg.Overview, 500), videoText(seg.Content, 1500)
				if overview != "" || content != "" {
					result.Segments = append(result.Segments, CanvasVideoSegment{CanvasVideoSpan: seg.span(), Overview: overview, Content: content})
				}
			}
		}
		if outlineErr == nil {
			result.addTopics(summary.Map.Nodes, 0)
		}
		if len(result.Segments) == 0 && len(result.Outline) == 0 {
			if skimErr != nil {
				return nil, skimErr
			}
			if outlineErr != nil {
				return nil, outlineErr
			}
			result.Note = "该场录播暂无平台生成的总结或知识点大纲。"
		} else if skimErr != nil {
			result.Note += "分段总结查询失败，仅展示大纲。"
		} else if outlineErr != nil {
			result.Note += "大纲查询失败，仅展示分段总结。"
		}
		return result, nil
	})
	if err != nil {
		return nil, "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "录播 %d  平台 AI 总结\n%s", out.RecordingID, out.Note)
	for _, seg := range out.Segments {
		fmt.Fprintf(&b, "\n[%s] %s", seg.TimeLabel, seg.Overview)
		if seg.Content != "" {
			b.WriteString("\n" + seg.Content)
		}
	}
	if len(out.Outline) > 0 {
		b.WriteString("\n\n知识点大纲\n" + strings.Join(out.Outline, "\n"))
	}
	return out, b.String(), nil
}
