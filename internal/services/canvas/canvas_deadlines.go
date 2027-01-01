package canvas

import (
	"context"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

type CanvasDeadlinesQuery struct {
	CanvasListQuery
	Start string `json:"start,omitempty" jsonschema:"上海日期 YYYY-MM-DD，默认今天。"`
	Days  int    `json:"days,omitempty" jsonschema:"含起始日在内的天数，1 至 90，默认 7。"`
}

type CanvasMissingQuery struct {
	CanvasListQuery
	Submittable bool `json:"submittable,omitempty" jsonschema:"为 true 时只请求 Canvas 仍允许提交的缺交项。"`
}

type CanvasSummaryQuery struct {
	Course *int `json:"course,omitempty" jsonschema:"仅统计该课程的作业。省略或传 null 会查学生身份有效的全部课程，可能跨学期。"`
}

type CanvasDeadline struct {
	ID       int    `json:"id"`
	CourseID int    `json:"courseId"`
	Course   string `json:"course,omitempty"`
	Name     string `json:"name"`
	DueAt    string `json:"dueAt,omitempty"`
	Status   string `json:"status"`
	URL      string `json:"url"`
}

type CanvasAssignmentCoverage struct {
	Checked int   `json:"checkedCourses"`
	Skipped []int `json:"skippedCourseIds"`
	Undated int   `json:"assignmentsWithoutDueDate"`
}

type CanvasAssignmentSummary struct {
	CanvasAssignmentCoverage
	Total       int            `json:"total"`
	ByStatus    map[string]int `json:"byStatus"`
	Start       string         `json:"start"`
	End         string         `json:"end"`
	Due         int            `json:"dueInWindow"`
	DueByStatus map[string]int `json:"dueByStatus"`
}

type CanvasDeadlinesResult struct {
	CanvasAssignmentCoverage
	Start    string           `json:"start"`
	End      string           `json:"end"`
	Total    int              `json:"total"`
	Items    []CanvasDeadline `json:"items"`
	NextPage *int             `json:"nextPage,omitempty"`
}

func (it CanvasDeadline) matchText() string { return it.Name + " " + it.Course }

func (it CanvasDeadline) text() string {
	due := "未提供截止时间"
	if it.DueAt != "" {
		due = "截止 " + shared.LocalTime(it.DueAt) + "（上海）"
	}
	return fmt.Sprintf("[%d] %s  %s  %s  %s\n%s", it.CourseID, it.Course, it.Name, due, it.Status, it.URL)
}

func canvasDeadline(courseID, id int, course, name, due, status string) (CanvasDeadline, bool) {
	item := CanvasDeadline{ID: id, CourseID: courseID, Course: canvasContentText(shared.CleanField(course)), Name: canvasContentText(shared.CleanField(name)), Status: status,
		URL: fmt.Sprintf("%s/courses/%d/assignments/%d", canvasOrigin, courseID, id)}
	if courseID <= 0 || id <= 0 || item.Name == "" {
		return CanvasDeadline{}, false
	}
	if due != "" {
		stamp, err := time.Parse(time.RFC3339, due)
		if err != nil {
			return CanvasDeadline{}, false
		}
		item.DueAt = stamp.In(shared.Shanghai).Format(time.RFC3339)
	}
	return item, true
}

// Use assignment due_at, not Planner. At SJTU the latter may be empty even for
// courses with deadlines. Keep one login snapshot for the entire aggregation.
func (c *Client) walkCanvasAssignments(ctx context.Context, courseID int, visit func(CanvasDeadline)) (*CanvasAssignmentCoverage, error) {
	return core.WithCredential(ctx, c.Store, core.ServiceCanvas, core.ValidateToken, func(token, _ string) (*CanvasAssignmentCoverage, error) {
		var courses []rawCanvasCourse
		if courseID > 0 {
			course, err := c.canvasCourse(ctx, token, courseID, false)
			if err != nil {
				return nil, err
			}
			courses = append(courses, course)
		} else {
			var err error
			courses, err = c.activeStudentCourses(ctx, token)
			if err != nil {
				return nil, err
			}
		}
		out := &CanvasAssignmentCoverage{Skipped: []int{}}
		for _, course := range courses {
			// Keep one course locally until every page succeeds. Retain neither
			// assignment descriptions nor the full submission records.
			var items []CanvasDeadline
			seen := map[int]bool{}
			path := fmt.Sprintf("courses/%d/assignments?include[]=submission", course.ID)
			err := walkCanvas(ctx, c, token, path, func(row rawCanvasAssignment) (bool, error) {
				if (row.CourseID != nil && *row.CourseID != course.ID) || row.ID <= 0 {
					return false, core.NewFailure(core.ErrResponse)
				}
				if seen[row.ID] {
					return true, nil
				}
				seen[row.ID] = true
				status := canvasSubmissionStatus(row)
				if row.DueAt == "" {
					items = append(items, CanvasDeadline{Status: status})
					return true, nil
				}
				item, ok := canvasDeadline(course.ID, row.ID, course.Name, row.Name, row.DueAt, status)
				if !ok {
					return false, core.NewFailure(core.ErrResponse)
				}
				items = append(items, item)
				return true, nil
			})
			if err != nil {
				if courseID != 0 || !(core.IsFailureCode(err, core.ErrDenied) || core.IsFailureCode(err, core.ErrNotFound)) {
					return nil, err
				}
				out.Skipped = append(out.Skipped, course.ID)
				continue
			}
			out.Checked++
			for _, item := range items {
				if item.DueAt == "" {
					out.Undated++
				}
				visit(item)
			}
		}
		return out, nil
	})
}

// DueAt has already been normalized to Shanghai time.
func (it CanvasDeadline) dueBetween(start, end string) bool {
	return it.DueAt != "" && it.DueAt[:10] >= start && it.DueAt[:10] <= end
}

func (c *Client) collectCanvasDeadlines(ctx context.Context, q CanvasDeadlinesQuery) (*CanvasDeadlinesResult, error) {
	if q.Start == "" {
		q.Start = c.Time().In(shared.Shanghai).Format(time.DateOnly)
	}
	start, err := time.ParseInLocation(time.DateOnly, q.Start, shared.Shanghai)
	days, daysErr := shared.ValidateLimit(q.Days, 7, 90)
	if err != nil || daysErr != nil || q.Course < 0 || start.Year() < 1 || start.AddDate(0, 0, days).Year() > 9999 {
		return nil, core.NewFailure(core.ErrUsage)
	}
	_, needle, err := shared.PageFilter(q.Query, 0)
	if err != nil {
		return nil, err
	}
	end := start.AddDate(0, 0, days)
	out := &CanvasDeadlinesResult{Start: q.Start, End: end.AddDate(0, 0, -1).Format(time.DateOnly), Items: []CanvasDeadline{}}
	coverage, err := c.walkCanvasAssignments(ctx, q.Course, func(item CanvasDeadline) {
		if item.dueBetween(out.Start, out.End) && strings.Contains(shared.NormalizeSearch(item.matchText()), needle) {
			out.Items = append(out.Items, item)
		}
	})
	if err != nil {
		return nil, err
	}
	out.CanvasAssignmentCoverage = *coverage
	slices.SortStableFunc(out.Items, func(a, b CanvasDeadline) int { return strings.Compare(a.DueAt, b.DueAt) })
	out.Total = len(out.Items)
	return out, nil
}

func (c *Client) GetCanvasAssignmentSummary(ctx context.Context, q CanvasSummaryQuery) (*CanvasAssignmentSummary, string, error) {
	id := 0
	if q.Course != nil {
		id = *q.Course
		if id <= 0 {
			return nil, "", core.NewFailure(core.ErrUsage)
		}
	}
	today := c.Time().In(shared.Shanghai)
	out := &CanvasAssignmentSummary{
		Start: today.Format(time.DateOnly), End: today.AddDate(0, 0, 6).Format(time.DateOnly),
		ByStatus: map[string]int{}, DueByStatus: map[string]int{},
	}
	coverage, err := c.walkCanvasAssignments(ctx, id, func(item CanvasDeadline) {
		out.Total++
		out.ByStatus[item.Status]++
		if item.dueBetween(out.Start, out.End) {
			out.Due++
			out.DueByStatus[item.Status]++
		}
	})
	if err != nil {
		return nil, "", err
	}
	out.CanvasAssignmentCoverage = *coverage
	var text strings.Builder
	if len(out.Skipped) > 0 {
		fmt.Fprintf(&text, "结果不完整。以下课程无权查看或不存在，已跳过 %v。\n", out.Skipped)
	}
	fmt.Fprintf(&text, "已查 %d 门课，共 %d 项作业，其中 %d 项未设截止时间，%d 项在 %s 至 %s（上海）到期。\n", out.Checked, out.Total, out.Undated, out.Due, out.Start, out.End)
	for _, status := range slices.Sorted(maps.Keys(out.ByStatus)) {
		fmt.Fprintf(&text, "%s %d 项，其中上述七天到期 %d 项。\n", status, out.ByStatus[status], out.DueByStatus[status])
	}
	text.WriteString("每项只计一种状态。已批改可能包含迟交或线下作业，不能据此推算完成率。")
	return out, text.String(), nil
}

func (c *Client) ListCanvasDeadlines(ctx context.Context, q CanvasDeadlinesQuery) (*CanvasDeadlinesResult, string, error) {
	page, err := shared.ValidatePage(q.Page)
	if err != nil {
		return nil, "", err
	}
	limit, err := shared.ValidateLimit(q.Limit, 15, 50)
	if err != nil {
		return nil, "", err
	}
	out, err := c.collectCanvasDeadlines(ctx, q)
	if err != nil {
		return nil, "", err
	}
	first := min((page-1)*limit, out.Total)
	last := min(first+limit, out.Total)
	if last < out.Total {
		out.NextPage = new(page + 1)
	}
	out.Items = out.Items[first:last]
	header := fmt.Sprintf("截止日期 %s 至 %s（上海）  已查 %d 门，匹配 %d 项。已查课程共 %d 项未设截止时间（筛选前）。\n", out.Start, out.End, out.Checked, out.Total, out.Undated)
	if len(out.Skipped) > 0 {
		header += fmt.Sprintf("结果不完整。以下课程无权查看或不存在，已跳过 %v。\n", out.Skipped)
	}
	return out, header + shared.FormatRows(out.Items, out.NextPage, CanvasDeadline.text), nil
}

func (c *Client) ListCanvasMissing(ctx context.Context, q CanvasMissingQuery) (CanvasPage[CanvasDeadline], string, error) {
	if q.Course < 0 {
		return CanvasPage[CanvasDeadline]{}, "", core.NewFailure(core.ErrUsage)
	}
	params := url.Values{"include[]": {"course"}}
	if q.Course > 0 {
		params.Set("course_ids[]", strconv.Itoa(q.Course))
	}
	if q.Submittable {
		params.Set("filter[]", "submittable")
	}
	type missing struct {
		ID       int    `json:"id"`
		Name     string `json:"name"`
		Due      string `json:"due_at"`
		CourseID int    `json:"course_id"`
		Course   struct {
			Name string `json:"name"`
		} `json:"course"`
	}
	p, err := canvasFetchPage(ctx, c, "users/self/missing_submissions?"+params.Encode(), q.CanvasListQuery,
		func(r missing) (CanvasDeadline, bool) {
			if q.Course != 0 && r.CourseID != q.Course {
				return CanvasDeadline{}, false
			}
			return canvasDeadline(r.CourseID, r.ID, r.Course.Name, r.Name, r.Due, "缺交")
		}, func(it CanvasDeadline, needle string) bool { return canvasTextMatches(it.matchText(), needle) })
	if err != nil {
		return p, "", err
	}
	return p, "Canvas 标记的缺交作业。补交资格请在课程页确认。\n" + shared.FormatRows(p.Items, p.NextPage, CanvasDeadline.text), nil
}
