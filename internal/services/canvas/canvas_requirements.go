package canvas

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

type CanvasRequirementsQuery struct {
	Course     int `json:"course" jsonschema:"Canvas 课程编号。"`
	Assignment int `json:"assignment" jsonschema:"同一课程下 list_canvas_assignments 返回的作业 id。"`
}

type CanvasRequirements struct {
	CourseID          int                    `json:"courseId"`
	ID                int                    `json:"assignmentId"`
	Name              string                 `json:"name"`
	Description       string                 `json:"description"`
	UnlockAt          string                 `json:"unlockAt,omitempty"`
	DueAt             string                 `json:"dueAt,omitempty"`
	LockAt            string                 `json:"lockAt,omitempty"`
	Locked            bool                   `json:"locked,omitempty"`
	SubmissionMethods []string               `json:"submissionMethods"`
	AllowedExtensions []string               `json:"allowedExtensions,omitempty"`
	AllowedAttempts   *int                   `json:"allowedAttempts,omitempty"`
	AttemptsNote      string                 `json:"attemptsNote,omitempty"`
	Criteria          []string               `json:"criteria"`
	CriteriaTotal     int                    `json:"criteriaTotal"`
	LinkedFiles       []CanvasAssignmentFile `json:"linkedFiles,omitempty"`
	MoreLinkedFiles   bool                   `json:"moreLinkedFiles,omitempty"`
	URL               string                 `json:"url"`
}

var canvasFileSuffix = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.+-]{0,31}$`)

type rawCanvasRequirements struct {
	CourseID  int    `json:"course_id"`
	ID        int    `json:"id"`
	Name      string `json:"name"`
	Published *bool  `json:"published"`
	Locked    *bool  `json:"locked_for_user"`
	LockInfo  struct {
		CanView       bool      `json:"can_view"`
		ContextModule *struct{} `json:"context_module"`
	} `json:"lock_info"`
	Description string     `json:"description"`
	Unlock      *time.Time `json:"unlock_at"`
	Due         *time.Time `json:"due_at"`
	Lock        *time.Time `json:"lock_at"`
	Types       []string   `json:"submission_types"`
	Extensions  []string   `json:"allowed_extensions"`
	Attempts    *int       `json:"allowed_attempts"`
	Rubric      []struct {
		Title  string `json:"description"`
		Detail string `json:"long_description"`
	} `json:"rubric"`
}

// Use the caller's credential for both the assignment and any subsequent file checks.
func (c *Client) canvasVisibleAssignment(ctx context.Context, token string, q CanvasRequirementsQuery) (*rawCanvasRequirements, error) {
	// Canvas's single-assignment "show" action records a module read.
	// Filter the list instead. Never request submissions or follow links.
	target, _ := url.Parse(fmt.Sprintf("%scourses/%d/assignments", canvasAPI, q.Course))
	target.RawQuery = url.Values{"assignment_ids[]": {strconv.Itoa(q.Assignment)}, "override_assignment_dates": {"true"}}.Encode()
	body, link, err := c.canvasGet(ctx, token, target)
	if err != nil {
		return nil, err
	}
	var rows []rawCanvasRequirements
	if json.Unmarshal(body, &rows) != nil || rows == nil || len(rows) > 1 || nextLinkPattern.MatchString(link) {
		return nil, core.NewFailure(core.ErrResponse)
	}
	if len(rows) == 0 {
		return nil, core.NewFailure(core.ErrNotFound)
	}
	r := &rows[0]
	if r.ID != q.Assignment || r.CourseID != q.Course || r.Published == nil || r.Locked == nil || shared.CleanField(r.Name) == "" {
		return nil, core.NewFailure(core.ErrResponse)
	}
	// Canvas AbstractAssignment#include_description? allows a closed assignment
	// to remain readable when can_view is explicit and no module lock applies.
	if !*r.Published || (*r.Locked && (!r.LockInfo.CanView || r.LockInfo.ContextModule != nil)) {
		return nil, core.NewFailure(core.ErrDenied)
	}
	return r, nil
}

func (c *Client) GetCanvasAssignmentRequirements(ctx context.Context, q CanvasRequirementsQuery) (*CanvasRequirements, string, error) {
	if q.Course <= 0 || q.Assignment <= 0 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	out, err := core.WithCredential(ctx, c.Store, core.ServiceCanvas, core.ValidateToken, func(token, _ string) (*CanvasRequirements, error) {
		r, err := c.canvasVisibleAssignment(ctx, token, q)
		if err != nil {
			return nil, err
		}
		if r.Attempts != nil && (*r.Attempts == 0 || *r.Attempts < -1) {
			return nil, core.NewFailure(core.ErrResponse)
		}
		it := &CanvasRequirements{
			CourseID: q.Course, ID: q.Assignment, Name: canvasContentText(shared.CleanField(r.Name)),
			Description: canvasPlainText(r.Description, 12000),
			Locked:      *r.Locked,
			UnlockAt:    canvasLocalTime(r.Unlock), DueAt: canvasLocalTime(r.Due), LockAt: canvasLocalTime(r.Lock),
			SubmissionMethods: []string{},
			Criteria:          []string{}, CriteriaTotal: len(r.Rubric),
			URL: fmt.Sprintf("%s/courses/%d/assignments/%d", canvasOrigin, q.Course, q.Assignment),
		}
		it.LinkedFiles, it.MoreLinkedFiles = canvasAssignmentFiles(r.Description, q.Course)
		labels := map[string]string{
			"online_upload": "上传文件", "online_text_entry": "在线文本", "online_url": "网址",
			"media_recording": "音视频", "student_annotation": "文档批注", "external_tool": "外部工具",
			"discussion_topic": "讨论", "online_quiz": "在线测验", "on_paper": "线下提交", "none": "无需提交",
		}
		// The assignment API serializes a missing attempt count as -1.
		// Quizzes and external tools can impose separate, stricter limits.
		native := len(r.Types) > 0
		for _, kind := range r.Types {
			switch kind {
			case "online_upload", "online_text_entry", "online_url", "media_recording", "student_annotation":
			default:
				native = false
			}
			label := labels[kind]
			if label == "" {
				label = "其他方式，请看原页"
			}
			if !slices.Contains(it.SubmissionMethods, label) {
				it.SubmissionMethods = append(it.SubmissionMethods, label)
			}
		}
		if native {
			it.AllowedAttempts = r.Attempts
		} else if slices.Contains(r.Types, "online_quiz") || slices.Contains(r.Types, "external_tool") {
			it.AttemptsNote = "测验和外部工具可能另有限制，请在对应原页核对次数。经典测验也可查 list_canvas_quizzes。"
		}
		if slices.Contains(r.Types, "online_upload") {
			if len(r.Extensions) > 100 {
				return nil, core.NewFailure(core.ErrResponse)
			}
			for _, raw := range r.Extensions {
				ext := strings.TrimPrefix(strings.TrimSpace(raw), ".")
				if !canvasFileSuffix.MatchString(ext) {
					return nil, core.NewFailure(core.ErrResponse)
				}
				it.AllowedExtensions = append(it.AllowedExtensions, ext)
			}
		}
		for _, criterion := range r.Rubric[:min(len(r.Rubric), 30)] {
			title := canvasPlainText(criterion.Title, 200)
			detail := canvasPlainText(criterion.Detail, 400)
			if title == "" && detail == "" {
				continue
			}
			it.Criteria = append(it.Criteria, strings.TrimSpace(title+" "+detail))
		}
		return it, nil
	})
	if err != nil {
		return nil, "", err
	}
	var text strings.Builder
	fmt.Fprintf(&text, "%s（上海时间）\n", out.Name)
	if out.Locked {
		fmt.Fprintln(&text, "作业已锁定，仍可查看说明。")
	}
	if out.UnlockAt != "" {
		fmt.Fprintln(&text, "开放", shared.LocalTime(out.UnlockAt))
	}
	if out.DueAt != "" {
		fmt.Fprintln(&text, "截止", shared.LocalTime(out.DueAt))
	} else {
		fmt.Fprintln(&text, "未提供截止时间")
	}
	if out.LockAt != "" {
		fmt.Fprintln(&text, "关闭", shared.LocalTime(out.LockAt))
	}
	if len(out.SubmissionMethods) > 0 {
		fmt.Fprintln(&text, "提交方式", strings.Join(out.SubmissionMethods, "、"))
	}
	if len(out.AllowedExtensions) > 0 {
		fmt.Fprintln(&text, "允许的扩展名", strings.Join(out.AllowedExtensions, "、"))
	}
	if a := out.AllowedAttempts; a != nil {
		if *a == -1 {
			fmt.Fprintln(&text, "作业设置不限提交次数")
		} else {
			fmt.Fprintf(&text, "作业设置允许提交 %d 次\n", *a)
		}
	}
	if out.AttemptsNote != "" {
		fmt.Fprintln(&text, out.AttemptsNote)
	}
	if out.Description != "" {
		fmt.Fprintln(&text, out.Description)
	}
	if len(out.LinkedFiles) > 0 {
		fmt.Fprintf(&text, "说明中链接的本课程文件（链接文字仅供参考，下载时请同时传入作业编号 %d）\n", out.ID)
		for _, file := range out.LinkedFiles {
			fmt.Fprintf(&text, "· #%d %s\n", file.ID, file.Label)
		}
		if out.MoreLinkedFiles {
			fmt.Fprintln(&text, "仅列出前 30 项，其余请看原页。")
		}
	}
	if out.CriteriaTotal > 0 {
		fmt.Fprintf(&text, "评分标准（列出 %d/%d 条）\n", len(out.Criteria), out.CriteriaTotal)
		for _, line := range out.Criteria {
			fmt.Fprintln(&text, "·", line)
		}
	}
	text.WriteString("如列出提交次数，该数字为作业设置。个人剩余次数、图片、附件与完整要求请核对原页。\n" + out.URL)
	return out, text.String(), nil
}
