package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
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

type CanvasDeadline struct {
	ID       int    `json:"id"`
	CourseID int    `json:"courseId"`
	Course   string `json:"course,omitempty"`
	Name     string `json:"name"`
	DueAt    string `json:"dueAt,omitempty"`
	Status   string `json:"status"`
	URL      string `json:"url"`
}

type CanvasDeadlinesResult struct {
	Start    string           `json:"start"`
	End      string           `json:"end"`
	Checked  int              `json:"checkedCourses"`
	Skipped  []int            `json:"skippedCourseIds"`
	Undated  int              `json:"assignmentsWithoutDueDate"`
	Total    int              `json:"total"`
	Items    []CanvasDeadline `json:"items"`
	NextPage *int             `json:"nextPage,omitempty"`
}

func (it CanvasDeadline) matchText() string { return it.Name + " " + it.Course }

func (it CanvasDeadline) text() string {
	due := "未提供截止时间"
	if it.DueAt != "" {
		due = "截止 " + LocalTime(it.DueAt) + "（上海）"
	}
	return fmt.Sprintf("[%d] %s  %s  %s  %s\n%s", it.CourseID, it.Course, it.Name, due, it.Status, it.URL)
}

func canvasDeadline(courseID, id int, course, name, due, status string) (CanvasDeadline, bool) {
	item := CanvasDeadline{ID: id, CourseID: courseID, Course: canvasContentText(CleanField(course)), Name: canvasContentText(CleanField(name)), Status: status,
		URL: fmt.Sprintf("%s/courses/%d/assignments/%d", canvasOrigin, courseID, id)}
	if courseID <= 0 || id <= 0 || item.Name == "" {
		return CanvasDeadline{}, false
	}
	if due != "" {
		stamp, err := time.Parse(time.RFC3339, due)
		if err != nil {
			return CanvasDeadline{}, false
		}
		item.DueAt = stamp.In(shanghaiLoc).Format(time.RFC3339)
	}
	return item, true
}

// Use assignment due_at, not Planner. At SJTU the latter may be empty even for
// courses with deadlines. Keep one login snapshot for the entire aggregation.
func (c *Client) collectCanvasDeadlines(ctx context.Context, q CanvasDeadlinesQuery) (*CanvasDeadlinesResult, error) {
	if q.Start == "" {
		q.Start = c.now().In(shanghaiLoc).Format(time.DateOnly)
	}
	start, err := time.ParseInLocation(time.DateOnly, q.Start, shanghaiLoc)
	days, daysErr := ValidateLimit(q.Days, 7, 90)
	if err != nil || daysErr != nil || q.Course < 0 || start.Year() < 1 || start.AddDate(0, 0, days).Year() > 9999 {
		return nil, core.NewFailure(core.ErrUsage)
	}
	_, needle, err := pageFilter(q.Query, 0)
	if err != nil {
		return nil, err
	}
	end := start.AddDate(0, 0, days)
	return core.WithCredential(ctx, c.Store, core.ServiceCanvas, core.ValidateToken, func(token, _ string) (*CanvasDeadlinesResult, error) {
		var courses []rawCanvasCourse
		if q.Course > 0 {
			target, _ := url.Parse(canvasAPI + "courses/" + strconv.Itoa(q.Course))
			body, _, err := c.canvasGet(ctx, token, target)
			if err != nil {
				return nil, err
			}
			var course rawCanvasCourse
			if json.Unmarshal(body, &course) != nil || course.ID != q.Course {
				return nil, core.NewFailure(core.ErrResponse)
			}
			courses = append(courses, course)
		} else {
			seen := map[int]bool{}
			err := walkCanvas(ctx, c, token, "courses?enrollment_state=active&enrollment_type=student", func(row rawCanvasCourse) (bool, error) {
				if row.ID <= 0 {
					return false, core.NewFailure(core.ErrResponse)
				}
				if !seen[row.ID] {
					seen[row.ID] = true
					courses = append(courses, row)
				}
				return true, nil
			})
			if err != nil {
				return nil, err
			}
		}
		out := &CanvasDeadlinesResult{Start: q.Start, End: end.AddDate(0, 0, -1).Format(time.DateOnly), Items: []CanvasDeadline{}, Skipped: []int{}}
		for _, course := range courses {
			// Commit a course only after all its pages have succeeded.
			before, undated := len(out.Items), out.Undated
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
				if row.DueAt == "" {
					out.Undated++
					return true, nil
				}
				item, ok := canvasDeadline(course.ID, row.ID, course.Name, row.Name, row.DueAt, canvasSubmissionStatus(row))
				if !ok {
					return false, core.NewFailure(core.ErrResponse)
				}
				// The timestamp has been normalized to Shanghai before comparing dates.
				date := item.DueAt[:10]
				if date >= out.Start && date <= out.End && strings.Contains(NormalizeSearch(item.matchText()), needle) {
					out.Items = append(out.Items, item)
				}
				return true, nil
			})
			if err != nil {
				if q.Course != 0 || !(core.IsFailureCode(err, core.ErrDenied) || core.IsFailureCode(err, core.ErrNotFound)) {
					return nil, err
				}
				out.Items = out.Items[:before]
				out.Undated = undated
				out.Skipped = append(out.Skipped, course.ID)
				continue
			}
			out.Checked++
		}
		slices.SortStableFunc(out.Items, func(a, b CanvasDeadline) int { return strings.Compare(a.DueAt, b.DueAt) })
		out.Total = len(out.Items)
		return out, nil
	})
}

func (c *Client) ListCanvasDeadlines(ctx context.Context, q CanvasDeadlinesQuery) (*CanvasDeadlinesResult, string, error) {
	page, err := ValidatePage(q.Page)
	if err != nil {
		return nil, "", err
	}
	limit, err := ValidateLimit(q.Limit, 15, 50)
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
	return out, header + FormatRows(out.Items, out.NextPage, CanvasDeadline.text), nil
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
		}, CanvasDeadline.matchText)
	if err != nil {
		return p, "", err
	}
	return p, "Canvas 标记的缺交作业。补交资格请在课程页确认。\n" + FormatRows(p.Items, p.NextPage, CanvasDeadline.text), nil
}
