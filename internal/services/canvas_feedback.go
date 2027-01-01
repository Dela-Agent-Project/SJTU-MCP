package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

type CanvasFeedbackQuery struct {
	Course     int `json:"course" jsonschema:"Canvas 课程编号。"`
	Assignment int `json:"assignment" jsonschema:"同一课程下 list_canvas_assignments 返回的作业 id。"`
}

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

// GetCanvasAssignmentFeedback reads the student's own submission status, published grade,
// and teacher/TA submission comments for a single Canvas assignment.
func (c *Client) GetCanvasAssignmentFeedback(ctx context.Context, q CanvasFeedbackQuery) (*CanvasAssignmentFeedback, string, error) {
	if q.Course <= 0 || q.Assignment <= 0 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	now := c.now()
	out, err := core.WithCredential(ctx, c.Store, core.ServiceCanvas, core.ValidateToken, func(token, _ string) (*CanvasAssignmentFeedback, error) {
		selfID, err := c.canvasSelfID(ctx, token)
		if err != nil {
			return nil, err
		}
		target, _ := url.Parse(fmt.Sprintf("%scourses/%d/assignments/%d/submissions/self", canvasAPI, q.Course, q.Assignment))
		target.RawQuery = url.Values{"include[]": {"submission_comments"}}.Encode()
		body, _, err := c.canvasGet(ctx, token, target)
		if err != nil {
			return nil, err
		}
		var raw struct {
			AssignmentID int        `json:"assignment_id"`
			UserID       int        `json:"user_id"`
			Workflow     string     `json:"workflow_state"`
			Attempt      *int       `json:"attempt"`
			SubmittedAt  *time.Time `json:"submitted_at"`
			GradedAt     *time.Time `json:"graded_at"`
			PostedAt     *time.Time `json:"posted_at"`
			Late         bool       `json:"late"`
			Missing      bool       `json:"missing"`
			Excused      bool       `json:"excused"`
			RedoRequest  bool       `json:"redo_request"`
			Score        *float64   `json:"score"`
			Grade        string     `json:"grade"`
			Matches      *bool      `json:"grade_matches_current_submission"`
			Attachments  []struct {
				DisplayName string `json:"display_name"`
				Filename    string `json:"filename"`
				Size        *int64 `json:"size"`
			} `json:"attachments"`
			Comments []struct {
				AuthorName string     `json:"author_name"`
				Comment    string     `json:"comment"`
				CreatedAt  *time.Time `json:"created_at"`
			} `json:"submission_comments"`
		}
		if json.Unmarshal(body, &raw) != nil || raw.AssignmentID != q.Assignment || raw.UserID != selfID {
			return nil, core.NewFailure(core.ErrResponse)
		}
		if raw.Attempt != nil && *raw.Attempt < 0 {
			return nil, core.NewFailure(core.ErrResponse)
		}

		// Reuse existing status logic.
		status := canvasSubmissionStatus(rawCanvasAssignment{
			Submission: &struct {
				WorkflowState string `json:"workflow_state"`
				SubmittedAt   string `json:"submitted_at"`
				Missing       bool   `json:"missing"`
				Late          bool   `json:"late"`
				Excused       bool   `json:"excused"`
				RedoRequest   bool   `json:"redo_request"`
			}{
				WorkflowState: raw.Workflow,
				SubmittedAt:   canvasLocalTime(raw.SubmittedAt),
				Missing:       raw.Missing,
				Late:          raw.Late,
				Excused:       raw.Excused,
				RedoRequest:   raw.RedoRequest,
			},
		})

		res := &CanvasAssignmentFeedback{
			CourseID:     q.Course,
			AssignmentID: q.Assignment,
			Status:       status,
			Attempt:      raw.Attempt,
			SubmittedAt:  canvasLocalTime(raw.SubmittedAt),
			GradedAt:     canvasLocalTime(raw.GradedAt),
			Late:         raw.Late,
			Missing:      raw.Missing,
			Excused:      raw.Excused,
			RedoRequest:  raw.RedoRequest,
			Comments:     []CanvasSubmissionComment{},
			URL:          fmt.Sprintf("%s/courses/%d/assignments/%d", canvasOrigin, q.Course, q.Assignment),
		}

		// Only expose score/grade when posted to the student and not excused.
		if !raw.Excused && raw.PostedAt != nil && !raw.PostedAt.After(now) {
			res.Score = raw.Score
			res.Grade = CleanField(raw.Grade)
			res.MatchesCurrentSubmission = raw.Matches
		}

		for _, att := range raw.Attachments[:min(len(raw.Attachments), 30)] {
			name := canvasContentText(CleanField(att.DisplayName))
			if name == "" {
				name = canvasContentText(CleanField(att.Filename))
			}
			if name == "" {
				continue
			}
			if att.Size != nil && *att.Size < 0 {
				return nil, core.NewFailure(core.ErrResponse)
			}
			res.Attachments = append(res.Attachments, CanvasSubmissionAttachment{Name: name, Size: att.Size})
		}

		for _, cm := range raw.Comments[:min(len(raw.Comments), 50)] {
			text := CleanText(cm.Comment, 2000)
			if text == "" {
				continue
			}
			res.Comments = append(res.Comments, CanvasSubmissionComment{
				Author:    CleanField(cm.AuthorName),
				CreatedAt: canvasLocalTime(cm.CreatedAt),
				Text:      text,
			})
		}
		return res, nil
	})
	if err != nil {
		return nil, "", err
	}

	var b strings.Builder
	fmt.Fprintf(&b, "作业 %d 提交状态：%s\n", out.AssignmentID, out.Status)
	if out.Attempt != nil && *out.Attempt > 0 {
		fmt.Fprintf(&b, "提交次数：%d\n", *out.Attempt)
	}
	if out.SubmittedAt != "" {
		fmt.Fprintf(&b, "提交时间：%s（上海）\n", LocalTime(out.SubmittedAt))
	}
	if out.GradedAt != "" {
		fmt.Fprintf(&b, "批改时间：%s（上海）\n", LocalTime(out.GradedAt))
	}
	if out.Score != nil || out.Grade != "" {
		parts := []string{}
		if out.Score != nil {
			parts = append(parts, fmt.Sprintf("得分 %g", *out.Score))
		}
		if out.Grade != "" {
			parts = append(parts, "等级 "+out.Grade)
		}
		line := "已公布评分：" + strings.Join(parts, "  ")
		if out.MatchesCurrentSubmission != nil && !*out.MatchesCurrentSubmission {
			line += "（属于之前的提交）"
		}
		fmt.Fprintln(&b, line)
	}
	if len(out.Attachments) > 0 {
		fmt.Fprintf(&b, "已提交附件（%d 个）：\n", len(out.Attachments))
		for _, att := range out.Attachments {
			fmt.Fprintf(&b, "· %s\n", att.Name)
		}
	}
	if len(out.Comments) == 0 {
		fmt.Fprintln(&b, "暂无评语。")
	} else {
		fmt.Fprintf(&b, "评语（%d 条）：\n", len(out.Comments))
		for _, cm := range out.Comments {
			meta := cm.Author
			if cm.CreatedAt != "" {
				if meta != "" {
					meta += "  "
				}
				meta += LocalTime(cm.CreatedAt)
			}
			if meta != "" {
				fmt.Fprintf(&b, "· %s：%s\n", meta, cm.Text)
			} else {
				fmt.Fprintf(&b, "· %s\n", cm.Text)
			}
		}
	}
	b.WriteString(out.URL)
	return out, b.String(), nil
}
