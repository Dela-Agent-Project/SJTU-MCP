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
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

type CanvasRecentQuery struct {
	Days  *int   `json:"days,omitempty" jsonschema:"包括今天的上海自然日数，1 至 30，默认 7。"`
	Query string `json:"query,omitempty" jsonschema:"在本机按课程名或公告标题筛选。"`
	Page  int    `json:"page,omitempty" jsonschema:"从 1 开始的页码。"`
	Limit int    `json:"limit,omitempty" jsonschema:"每页 1 至 50 项，默认 15 项。"`
}

type CanvasRecentAnnouncement struct {
	ID       int    `json:"id"`
	CourseID int    `json:"courseId"`
	Course   string `json:"course"`
	Title    string `json:"title"`
	PostedAt string `json:"postedAt"`
	URL      string `json:"url"`
}

type CanvasRecentResult struct {
	Start    string                     `json:"start"`
	End      string                     `json:"end"`
	Checked  int                        `json:"checkedCourses"`
	Skipped  []int                      `json:"skippedCourseIds"`
	Total    int                        `json:"total"`
	Items    []CanvasRecentAnnouncement `json:"items"`
	NextPage *int                       `json:"nextPage,omitempty"`
}

func (c *Client) ListCanvasRecentAnnouncements(ctx context.Context, q CanvasRecentQuery) (*CanvasRecentResult, string, error) {
	days := 7
	if q.Days != nil {
		days = *q.Days
	}
	page, filter, err := shared.PageFilter(q.Query, q.Page)
	limit, limitErr := shared.ValidateLimit(q.Limit, 15, 50)
	if days < 1 || days > 30 || err != nil || limitErr != nil {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	now := c.Time().In(shared.Shanghai)
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, shared.Shanghai).AddDate(0, 0, 1-days)
	out, err := core.WithCredential(ctx, c.Store, core.ServiceCanvas, core.ValidateToken, func(token, _ string) (*CanvasRecentResult, error) {
		courses, err := c.activeStudentCourses(ctx, token)
		if err != nil {
			return nil, err
		}
		p := &CanvasRecentResult{Start: start.Format(time.DateOnly), End: now.Format(time.DateOnly), Skipped: []int{}, Items: []CanvasRecentAnnouncement{}}
		// The announcements endpoint checks permission for the entire batch.
		// Accumulate locally until every page in the batch succeeds.
		fetch := func(batch []rawCanvasCourse) error {
			args := url.Values{"active_only": {"true"}, "start_date": {start.UTC().Format(time.RFC3339)}, "end_date": {now.UTC().Format(time.RFC3339)}}
			byCode := map[string]rawCanvasCourse{}
			for _, course := range batch {
				code := "course_" + strconv.Itoa(course.ID)
				args.Add("context_codes[]", code)
				byCode[code] = course
			}
			type announcement struct {
				ID        int        `json:"id"`
				Context   string     `json:"context_code"`
				Title     string     `json:"title"`
				PostedAt  *time.Time `json:"posted_at"`
				Delayed   *time.Time `json:"delayed_post_at"`
				Published *bool      `json:"published"`
			}
			var items []CanvasRecentAnnouncement
			seen := map[[2]int]bool{}
			err := walkCanvas(ctx, c, token, "announcements?"+args.Encode(), func(row announcement) (bool, error) {
				course, ok := byCode[row.Context]
				if !ok || row.ID <= 0 {
					return false, core.NewFailure(core.ErrResponse)
				}
				if row.Published != nil && !*row.Published || row.PostedAt == nil || row.PostedAt.Before(start) || row.PostedAt.After(now) || row.Delayed != nil && row.Delayed.After(now) {
					return true, nil
				}
				key := [2]int{course.ID, row.ID}
				if seen[key] {
					return true, nil
				}
				seen[key] = true
				title := canvasContentText(shared.CleanField(row.Title))
				name := canvasContentText(shared.CleanField(course.Name))
				if name == "" {
					name = canvasContentText(shared.CleanField(course.CourseCode))
				}
				if title == "" {
					return false, core.NewFailure(core.ErrResponse)
				}
				if canvasTextMatches(name+" "+title, filter) {
					items = append(items, CanvasRecentAnnouncement{ID: row.ID, CourseID: course.ID, Course: name, Title: title,
						PostedAt: row.PostedAt.In(shared.Shanghai).Format(time.RFC3339),
						URL:      fmt.Sprintf("%s/courses/%d/discussion_topics/%d", canvasOrigin, course.ID, row.ID)})
				}
				return true, nil
			})
			if err == nil {
				p.Items = append(p.Items, items...)
				p.Checked += len(batch)
			}
			return err
		}
		unavailable := func(err error) bool {
			return core.IsFailureCode(err, core.ErrDenied) || core.IsFailureCode(err, core.ErrNotFound)
		}
		for batch := range slices.Chunk(courses, 20) {
			err := fetch(batch)
			if err == nil {
				continue
			}
			if !unavailable(err) {
				return nil, err
			}
			for i, course := range batch {
				if len(batch) > 1 {
					err = fetch(batch[i : i+1])
				}
				if unavailable(err) {
					p.Skipped = append(p.Skipped, course.ID)
				} else if err != nil {
					return nil, err
				}
			}
		}
		slices.SortStableFunc(p.Items, func(a, b CanvasRecentAnnouncement) int { return strings.Compare(b.PostedAt, a.PostedAt) })
		p.Total = len(p.Items)
		first := min((page-1)*limit, p.Total)
		last := min(first+limit, p.Total)
		if last < p.Total {
			p.NextPage = new(page + 1)
		}
		p.Items = p.Items[first:last]
		return p, nil
	})
	if err != nil {
		return nil, "", err
	}
	text := fmt.Sprintf("上海日期 %s 至 %s  已查 %d 门，匹配 %d 条。仅列标题，正文可按课程另查。\n", out.Start, out.End, out.Checked, out.Total)
	if len(out.Skipped) > 0 {
		text += fmt.Sprintf("结果不完整，未查到的课程编号 %v。\n", out.Skipped)
	}
	text += shared.FormatRows(out.Items, out.NextPage, func(it CanvasRecentAnnouncement) string {
		return fmt.Sprintf("%s  [%d] %s  %s\n%s", shared.LocalTime(it.PostedAt), it.CourseID, it.Course, it.Title, it.URL)
	})
	return out, text, nil
}
