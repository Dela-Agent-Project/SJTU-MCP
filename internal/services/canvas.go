package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

const (
	canvasOrigin = "https://oc.sjtu.edu.cn"
	canvasAPI    = canvasOrigin + "/api/v1/"
)

var nextLinkPattern = regexp.MustCompile(`(?i)<([^>]+)>\s*;\s*rel="?next"?`)

func canvasAuth(token string) map[string]string {
	return map[string]string{"Authorization": "Bearer " + token}
}

// CheckCanvas verifies a Canvas personal access token online.
func (c *Client) CheckCanvas(ctx context.Context, token string) error {
	u, _ := url.Parse(canvasAPI + "users/self/profile")
	body, _, err := c.GetJSON(ctx, u, canvasAuth(token))
	if err != nil {
		return err
	}
	var profile struct {
		ID int `json:"id"`
	}
	if err := json.Unmarshal(body, &profile); err != nil || profile.ID <= 0 {
		return core.NewFailure(core.ErrResponse)
	}
	return nil
}

// CanvasListQuery holds common list/search/pagination parameters for Canvas endpoints.
type CanvasListQuery struct {
	Course int    `json:"course,omitempty" jsonschema:"可选的 Canvas 课程 id，由 list_canvas_courses 返回。"`
	Query  string `json:"query,omitempty" jsonschema:"在本地按标题或课程名筛选。"`
	Page   int    `json:"page,omitempty" jsonschema:"从 1 开始的页码。"`
	Limit  int    `json:"limit,omitempty" jsonschema:"每页 1 至 50 项，默认 15 项。"`
}

// CanvasPage is a generic paginated Canvas result.
type CanvasPage[T any] struct {
	Items    []T  `json:"items"`
	NextPage *int `json:"nextPage"`
}

// canvasGet distinguishes a denied course from an expired session.
func (c *Client) canvasGet(ctx context.Context, token string, target *url.URL) ([]byte, string, error) {
	body, link, err := c.GetJSON(ctx, target, canvasAuth(token))
	if core.IsFailureCode(err, core.ErrExpired) || core.IsFailureCode(err, core.ErrDenied) {
		if checkErr := c.CheckCanvas(ctx, token); checkErr != nil {
			return nil, "", checkErr
		}
		return nil, "", core.NewFailure(core.ErrDenied)
	}
	return body, link, err
}

// walkCanvas follows Canvas's Link headers under one credential snapshot.
// The visitor returns false when the requested page is full.
func walkCanvas[Raw any](ctx context.Context, c *Client, token, relPath string, visit func(Raw) (bool, error)) error {
	first, err := url.Parse(canvasAPI + relPath)
	if err != nil {
		return core.NewFailure(core.ErrResponse)
	}
	params := first.Query()
	params.Set("per_page", "50")
	first.RawQuery = params.Encode()
	current := first
	seen := map[string]bool{}
	for {
		if seen[current.String()] || len(seen) >= 20 {
			return core.NewFailure(core.ErrPagination)
		}
		seen[current.String()] = true
		body, link, err := c.canvasGet(ctx, token, current)
		if err != nil {
			return err
		}
		var batch []Raw
		if err := json.Unmarshal(body, &batch); err != nil || batch == nil {
			return core.NewFailure(core.ErrResponse)
		}
		for _, raw := range batch {
			more, err := visit(raw)
			if err != nil || !more {
				return err
			}
		}
		m := nextLinkPattern.FindStringSubmatch(link)
		if len(m) < 2 {
			return nil
		}
		// Never forward Authorization to another origin or another Canvas API path.
		nextRef, err := url.Parse(m[1])
		if err != nil {
			return core.NewFailure(core.ErrResponse)
		}
		next := first.ResolveReference(nextRef)
		if strings.ToLower(next.Scheme)+"://"+strings.ToLower(next.Host) != canvasOrigin || next.Path != first.Path || next.User != nil {
			return core.NewFailure(core.ErrResponse)
		}
		current = next
	}
}

func canvasFetchPage[Raw any, Out any](
	ctx context.Context,
	c *Client,
	relPath string,
	q CanvasListQuery,
	convert func(Raw) (Out, bool),
	matchText func(Out) string,
) (CanvasPage[Out], error) {
	page, needle, err := pageFilter(q.Query, q.Page)
	if err != nil {
		return CanvasPage[Out]{}, err
	}
	limit, err := ValidateLimit(q.Limit, 15, 50)
	if err != nil {
		return CanvasPage[Out]{}, err
	}
	start := (page - 1) * limit
	return core.WithCredential(ctx, c.Store, core.ServiceCanvas, core.ValidateToken, func(token, _ string) (CanvasPage[Out], error) {
		result := CanvasPage[Out]{Items: []Out{}}
		found := 0
		err := walkCanvas(ctx, c, token, relPath, func(raw Raw) (bool, error) {
			item, ok := convert(raw)
			if !ok {
				return false, core.NewFailure(core.ErrResponse)
			}
			if needle != "" && !strings.Contains(NormalizeSearch(matchText(item)), needle) {
				return true, nil
			}
			if len(result.Items) == limit {
				result.NextPage = new(page + 1)
				return false, nil
			}
			if found >= start {
				result.Items = append(result.Items, item)
			}
			found++
			return true, nil
		})
		return result, err
	})
}

// CanvasCourse is a projected Canvas course record.
type CanvasCourse struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Code string `json:"code,omitempty"`
	Term string `json:"term,omitempty"`
	URL  string `json:"url"`
}

type rawCanvasCourse struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	CourseCode string `json:"course_code"`
	Syllabus   string `json:"syllabus_body"`
	Weighted   *bool  `json:"apply_assignment_group_weights"`
	Term       *struct {
		Name string `json:"name"`
	} `json:"term"`
}

func (c *Client) canvasCourse(ctx context.Context, token string, id int, syllabus bool) (rawCanvasCourse, error) {
	target, _ := url.Parse(fmt.Sprintf("%scourses/%d", canvasAPI, id))
	if syllabus {
		target.RawQuery = url.Values{"include[]": {"syllabus_body"}}.Encode()
	}
	body, _, err := c.canvasGet(ctx, token, target)
	if err != nil {
		return rawCanvasCourse{}, err
	}
	var course rawCanvasCourse
	if json.Unmarshal(body, &course) != nil || course.ID != id {
		return rawCanvasCourse{}, core.NewFailure(core.ErrResponse)
	}
	return course, nil
}

// ListCanvasCourses lists visible Canvas courses.
func (c *Client) ListCanvasCourses(ctx context.Context, q CanvasListQuery) (CanvasPage[CanvasCourse], string, error) {
	page, err := canvasFetchPage(ctx, c, "courses?include[]=term", q,
		func(r rawCanvasCourse) (CanvasCourse, bool) {
			if r.ID <= 0 {
				return CanvasCourse{}, false
			}
			name := CleanField(r.Name)
			code := CleanField(r.CourseCode)
			if name == "" {
				name = code
			}
			if name == "" {
				name = "未命名课程"
			}
			term := ""
			if r.Term != nil {
				term = CleanField(r.Term.Name)
			}
			return CanvasCourse{
				ID:   r.ID,
				Name: name,
				Code: code,
				Term: term,
				URL:  fmt.Sprintf("%s/courses/%d", canvasOrigin, r.ID),
			}, true
		},
		func(item CanvasCourse) string { return item.Name + " " + item.Code + " " + item.Term },
	)
	if err != nil {
		return page, "", err
	}
	text := FormatRows(page.Items, page.NextPage, func(it CanvasCourse) string {
		return strings.TrimRight(fmt.Sprintf("%d  %s  %s  %s", it.ID, it.Name, it.Term, it.Code), " ")
	})
	return page, text, nil
}

// CanvasAssignment is a projected Canvas assignment with submission state.
type CanvasAssignment struct {
	ID          int      `json:"id"`
	GroupID     int      `json:"assignmentGroupId,omitempty"`
	Name        string   `json:"name"`
	DueAt       string   `json:"dueAt,omitempty"`
	Status      string   `json:"status"`
	SubmittedAt string   `json:"submittedAt,omitempty"`
	Points      *float64 `json:"points,omitempty"`
	Description string   `json:"description"`
	URL         string   `json:"url"`
}

type rawCanvasAssignment struct {
	CourseID        *int     `json:"course_id"`
	GroupID         int      `json:"assignment_group_id"`
	ID              int      `json:"id"`
	Name            string   `json:"name"`
	Description     string   `json:"description"`
	DueAt           string   `json:"due_at"`
	SubmissionTypes []string `json:"submission_types"`
	PointsPossible  *float64 `json:"points_possible"`
	Submission      *struct {
		WorkflowState string `json:"workflow_state"`
		SubmittedAt   string `json:"submitted_at"`
		Missing       bool   `json:"missing"`
		Late          bool   `json:"late"`
		Excused       bool   `json:"excused"`
		RedoRequest   bool   `json:"redo_request"`
	} `json:"submission"`
}

func canvasSubmissionStatus(r rawCanvasAssignment) string {
	if s := r.Submission; s != nil {
		if s.Excused {
			return "已豁免"
		}
		if s.RedoRequest {
			return "需重交"
		}
		if s.Missing {
			return "缺交"
		}
		if s.WorkflowState == "graded" {
			return "已批改"
		}
		if s.SubmittedAt != "" || s.WorkflowState == "submitted" || s.WorkflowState == "pending_review" {
			if s.Late {
				return "已迟交"
			}
			return "已提交"
		}
	}
	if len(r.SubmissionTypes) > 0 && !slices.ContainsFunc(r.SubmissionTypes, func(t string) bool {
		return t != "on_paper" && t != "none"
	}) {
		return "线下或无需提交"
	}
	if r.Submission != nil && r.Submission.WorkflowState == "unsubmitted" {
		return "未提交"
	}
	return "状态未知"
}

// ListCanvasAssignments lists assignments and submission status for a Canvas course.
func (c *Client) ListCanvasAssignments(ctx context.Context, q CanvasListQuery) (CanvasPage[CanvasAssignment], string, error) {
	if q.Course <= 0 {
		return CanvasPage[CanvasAssignment]{}, "", core.NewFailure(core.ErrUsage)
	}
	path := fmt.Sprintf("courses/%d/assignments?include[]=submission", q.Course)
	page, err := canvasFetchPage(ctx, c, path, q,
		func(r rawCanvasAssignment) (CanvasAssignment, bool) {
			if r.ID <= 0 || r.GroupID < 0 || (r.CourseID != nil && *r.CourseID != q.Course) {
				return CanvasAssignment{}, false
			}
			submittedAt := ""
			if r.Submission != nil {
				submittedAt = CleanField(r.Submission.SubmittedAt)
			}
			return CanvasAssignment{
				ID:          r.ID,
				GroupID:     r.GroupID,
				Name:        canvasContentText(CleanField(r.Name)),
				DueAt:       CleanField(r.DueAt),
				Status:      canvasSubmissionStatus(r),
				SubmittedAt: submittedAt,
				Points:      r.PointsPossible,
				Description: canvasPlainText(r.Description, 2500),
				URL:         fmt.Sprintf("%s/courses/%d/assignments/%d", canvasOrigin, q.Course, r.ID),
			}, true
		},
		func(it CanvasAssignment) string { return it.Name },
	)
	if err != nil {
		return page, "", err
	}
	text := FormatRows(page.Items, page.NextPage, func(a CanvasAssignment) string {
		due := "未设截止时间"
		if a.DueAt != "" {
			due = fmt.Sprintf("截止 %s（上海）", LocalTime(a.DueAt))
		}
		label := a.Name
		if a.GroupID > 0 {
			label += fmt.Sprintf("  [作业 %d · 分组 %d]", a.ID, a.GroupID)
		}
		return fmt.Sprintf("%s  %s  %s\n%s\n%s", label, a.Status, due, a.Description, a.URL)
	})
	return page, text, nil
}

// CanvasAnnouncement is a projected Canvas course announcement.
type CanvasAnnouncement struct {
	ID       int    `json:"id"`
	Title    string `json:"title"`
	PostedAt string `json:"postedAt,omitempty"`
	Text     string `json:"text"`
	URL      string `json:"url"`
}

type rawCanvasAnnouncement struct {
	ID       int    `json:"id"`
	Title    string `json:"title"`
	PostedAt string `json:"posted_at"`
	Message  string `json:"message"`
}

// ListCanvasAnnouncements lists announcements for a Canvas course.
func (c *Client) ListCanvasAnnouncements(ctx context.Context, q CanvasListQuery) (CanvasPage[CanvasAnnouncement], string, error) {
	if q.Course <= 0 {
		return CanvasPage[CanvasAnnouncement]{}, "", core.NewFailure(core.ErrUsage)
	}
	path := fmt.Sprintf("courses/%d/discussion_topics?only_announcements=true", q.Course)
	page, err := canvasFetchPage(ctx, c, path, q,
		func(r rawCanvasAnnouncement) (CanvasAnnouncement, bool) {
			if r.ID <= 0 {
				return CanvasAnnouncement{}, false
			}
			return CanvasAnnouncement{
				ID:       r.ID,
				Title:    CleanField(r.Title),
				PostedAt: CleanField(r.PostedAt),
				Text:     PlainTextHTML(r.Message, 3000),
				URL:      fmt.Sprintf("%s/courses/%d/discussion_topics/%d", canvasOrigin, q.Course, r.ID),
			}, true
		},
		func(it CanvasAnnouncement) string { return it.Title },
	)
	if err != nil {
		return page, "", err
	}
	text := FormatRows(page.Items, page.NextPage, func(a CanvasAnnouncement) string {
		return fmt.Sprintf("%s  %s\n%s\n%s", a.Title, LocalTime(a.PostedAt), a.Text, a.URL)
	})
	return page, text, nil
}

// CanvasFile is a projected Canvas course file (never exposing signed verifier download URLs).
type CanvasFile struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	Size      *int64 `json:"size,omitempty"`
	UpdatedAt string `json:"updatedAt,omitempty"`
	Locked    bool   `json:"locked,omitempty"`
	URL       string `json:"url"`
}

type rawCanvasFile struct {
	ID            int    `json:"id"`
	DisplayName   string `json:"display_name"`
	Size          *int64 `json:"size"`
	UpdatedAt     string `json:"updated_at"`
	LockedForUser bool   `json:"locked_for_user"`
}

// ListCanvasFiles lists files for a Canvas course.
func (c *Client) ListCanvasFiles(ctx context.Context, q CanvasListQuery) (CanvasPage[CanvasFile], string, error) {
	if q.Course <= 0 {
		return CanvasPage[CanvasFile]{}, "", core.NewFailure(core.ErrUsage)
	}
	path := fmt.Sprintf("courses/%d/files", q.Course)
	page, err := canvasFetchPage(ctx, c, path, q,
		func(r rawCanvasFile) (CanvasFile, bool) {
			if r.ID <= 0 {
				return CanvasFile{}, false
			}
			return CanvasFile{
				ID:        r.ID,
				Name:      CleanField(r.DisplayName),
				Size:      r.Size,
				UpdatedAt: CleanField(r.UpdatedAt),
				Locked:    r.LockedForUser,
				URL:       fmt.Sprintf("%s/courses/%d/files/%d", canvasOrigin, q.Course, r.ID),
			}, true
		},
		func(it CanvasFile) string { return it.Name },
	)
	if err != nil {
		return page, "", err
	}
	text := FormatRows(page.Items, page.NextPage, func(f CanvasFile) string {
		locked := ""
		if f.Locked {
			locked = "[锁定] "
		}
		return fmt.Sprintf("%s  %s%s", f.Name, locked, f.URL)
	})
	return page, text, nil
}
