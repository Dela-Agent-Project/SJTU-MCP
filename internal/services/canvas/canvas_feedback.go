package canvas

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

type CanvasSubmissionComment struct {
	Author    string `json:"author,omitempty"`
	CreatedAt string `json:"createdAt,omitempty"`
	Text      string `json:"text"`
}

type CanvasSubmissionAttachment struct {
	Name string `json:"name"`
	Size *int64 `json:"size,omitempty"`
}

type CanvasAssignmentFeedback struct {
	CourseID                 int                          `json:"courseId"`
	AssignmentID             int                          `json:"assignmentId"`
	Status                   string                       `json:"status"`
	Attempt                  *int                         `json:"attempt,omitempty"`
	SubmittedAt              string                       `json:"submittedAt,omitempty"`
	GradedAt                 string                       `json:"gradedAt,omitempty"`
	Late                     bool                         `json:"late,omitempty"`
	Missing                  bool                         `json:"missing,omitempty"`
	Excused                  bool                         `json:"excused,omitempty"`
	RedoRequest              bool                         `json:"redoRequest,omitempty"`
	Score                    *float64                     `json:"score,omitempty"`
	Grade                    string                       `json:"grade,omitempty"`
	MatchesCurrentSubmission *bool                        `json:"matchesCurrentSubmission,omitempty"`
	Attachments              []CanvasSubmissionAttachment `json:"attachments,omitempty"`
	Comments                 []CanvasSubmissionComment    `json:"comments"`
	URL                      string                       `json:"url"`
}

func (c *Client) GetCanvasAssignmentFeedback(ctx context.Context, q CanvasAssignmentQuery) (*CanvasAssignmentFeedback, string, error) {
	if q.Course <= 0 || q.Assignment <= 0 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	result, err := core.WithCredential(ctx, c.Store, core.ServiceCanvas, core.ValidateToken, func(token, _ string) (*CanvasAssignmentFeedback, error) {
		self, err := c.canvasSelfID(ctx, token)
		if err != nil {
			return nil, err
		}
		path := fmt.Sprintf("courses/%d/assignments/%d", q.Course, q.Assignment)
		u, _ := url.Parse(canvasAPI + path + "/submissions/self")
		u.RawQuery = url.Values{"include[]": {"submission_comments"}}.Encode()
		body, _, err := c.canvasGet(ctx, token, u)
		if err != nil {
			return nil, err
		}
		var row struct {
			rawCanvasSubmission
			rawCanvasGrade
			Attempt     *int       `json:"attempt"`
			GradedAt    *time.Time `json:"graded_at"`
			Attachments []struct {
				DisplayName string `json:"display_name"`
				Filename    string `json:"filename"`
				Size        *int64 `json:"size"`
			} `json:"attachments"`
			Comments []struct {
				Author    string     `json:"author_name"`
				Text      string     `json:"comment"`
				CreatedAt *time.Time `json:"created_at"`
				Hidden    bool       `json:"hidden"`
				Draft     bool       `json:"draft"`
			} `json:"submission_comments"`
		}
		if json.Unmarshal(body, &row) != nil || row.UserID != self || row.AssignmentID != q.Assignment || row.Attempt != nil && *row.Attempt < 0 {
			return nil, core.NewFailure(core.ErrResponse)
		}
		out := &CanvasAssignmentFeedback{
			CourseID: q.Course, AssignmentID: q.Assignment, URL: canvasOrigin + "/" + path,
			Status:  canvasSubmissionStatus(rawCanvasAssignment{Submission: &row.rawCanvasSubmission}),
			Attempt: row.Attempt, Late: row.Late, Missing: row.Missing, Excused: row.Excused, RedoRequest: row.RedoRequest,
			Comments: []CanvasSubmissionComment{},
		}
		if row.SubmittedAt != "" {
			submitted, err := time.Parse(time.RFC3339, row.SubmittedAt)
			if err != nil {
				return nil, core.NewFailure(core.ErrResponse)
			}
			out.SubmittedAt = canvasLocalTime(&submitted)
		}
		if !row.Excused && row.posted(c.Time()) {
			out.Score = row.Score
			out.Grade = canvasContentText(shared.CleanField(row.Grade))
			out.GradedAt = canvasLocalTime(row.GradedAt)
			out.MatchesCurrentSubmission = row.Matches
		}
		for _, f := range row.Attachments[:min(len(row.Attachments), 30)] {
			name := shared.CleanField(f.DisplayName)
			if name == "" {
				name = shared.CleanField(f.Filename)
			}
			if name == "" {
				continue
			}
			if f.Size != nil && *f.Size < 0 {
				return nil, core.NewFailure(core.ErrResponse)
			}
			out.Attachments = append(out.Attachments, CanvasSubmissionAttachment{Name: canvasContentText(name), Size: f.Size})
		}
		for _, cm := range row.Comments {
			if cm.Draft || cm.Hidden {
				continue
			}
			if text := canvasPlainText(cm.Text, 2000); text != "" {
				out.Comments = append(out.Comments, CanvasSubmissionComment{Author: canvasContentText(shared.CleanField(cm.Author)), Text: text, CreatedAt: canvasLocalTime(cm.CreatedAt)})
				if len(out.Comments) == 50 {
					break
				}
			}
		}
		return out, nil
	})
	if err != nil {
		return nil, "", err
	}
	return result, result.text(), nil
}

func (out *CanvasAssignmentFeedback) text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "作业 %d  %s", out.AssignmentID, out.Status)
	if out.Attempt != nil && *out.Attempt > 0 {
		fmt.Fprintf(&b, "  第 %d 次提交", *out.Attempt)
	}
	if out.SubmittedAt != "" {
		fmt.Fprintf(&b, "  %s（上海）", shared.LocalTime(out.SubmittedAt))
	}
	if out.Score != nil {
		fmt.Fprintf(&b, "\n得分 %g", *out.Score)
	}
	if out.Grade != "" && (out.Score == nil || fmt.Sprint(*out.Score) != out.Grade) {
		fmt.Fprintf(&b, "\n等级 %s", out.Grade)
	}
	if out.MatchesCurrentSubmission != nil && !*out.MatchesCurrentSubmission {
		b.WriteString("（对应之前的提交）")
	}
	if out.GradedAt != "" {
		fmt.Fprintf(&b, "\n批改时间 %s（上海）", shared.LocalTime(out.GradedAt))
	}
	for _, f := range out.Attachments {
		fmt.Fprintf(&b, "\n附件  %s", f.Name)
	}
	if len(out.Comments) == 0 {
		b.WriteString("\n暂无可见评语。")
	}
	for _, cm := range out.Comments {
		fmt.Fprintf(&b, "\n· %s  %s\n%s", cm.Author, shared.LocalTime(cm.CreatedAt), cm.Text)
	}
	return b.String() + "\n" + out.URL
}
