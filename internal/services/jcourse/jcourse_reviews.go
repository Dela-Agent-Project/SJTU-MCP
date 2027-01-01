package jcourse

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

type JCourseReviewSearch struct {
	Query    string `json:"query,omitempty" jsonschema:"发给选课社区的点评关键词。"`
	Semester string `json:"semester,omitempty" jsonschema:"学期原值，例如 2025-2026-1。"`
	Rating   *int   `json:"rating,omitempty" jsonschema:"筛选 1 至 5 星的某一档点评。"`
	OrderBy  string `json:"orderBy,omitempty" jsonschema:"created_at 发布时间，updated_at 更新时间，like_count 赞同数，rating 星级。默认由社区排序。"`
	Ascend   bool   `json:"ascend,omitempty" jsonschema:"改为升序，默认降序。"`
	Page     int    `json:"page,omitempty" jsonschema:"页码从 1 开始。"`
	Limit    int    `json:"limit,omitempty" jsonschema:"每页最多 50 条，默认 10 条。"`
}

type JCourseReviewsQuery struct {
	Course int `json:"course" jsonschema:"选课社区课程编号。"`
	JCourseReviewSearch
}

type JCourseFeedQuery struct {
	FollowedOnly bool `json:"followedOnly,omitempty" jsonschema:"设为 true 仅查询当前账号关注课程的点评，默认查全站可见点评。"`
	JCourseReviewSearch
}

type JCourseReviewQuery struct {
	ID int `json:"id" jsonschema:"从选课社区点评列表取得的点评编号。"`
}

type JCourseReview struct {
	ID         int     `json:"id"`
	CourseID   int     `json:"course_id"`
	CourseName string  `json:"course_name,omitempty"`
	Teacher    string  `json:"teacher,omitempty"`
	Semester   string  `json:"semester,omitempty"`
	Rating     float64 `json:"rating"`
	Score      string  `json:"score,omitempty"`
	Content    string  `json:"content"`
	CreatedAt  string  `json:"created_at,omitempty"`
	UpdatedAt  string  `json:"updated_at,omitempty"`
	LikeCount  *int    `json:"like_count,omitempty"`
	URL        string  `json:"url"`
}

// Ignore author IDs, personal votes and moderation fields, even if
// the logged-in user has enough permissions to see them.
type rawJCourseReview struct {
	JCourseReview
	Course *rawJCourseCourse `json:"course"`
	Vote   struct {
		Likes *int `json:"like_count"`
	} `json:"vote"`
}

func (r rawJCourseReview) project(limit int) (JCourseReview, bool) {
	item := r.JCourseReview
	if item.ID <= 0 || item.CourseID <= 0 || item.Rating < 1 || item.Rating > 5 || (r.Vote.Likes != nil && *r.Vote.Likes < 0) {
		return JCourseReview{}, false
	}
	item.CourseName, item.Teacher = "", ""
	if r.Course != nil {
		if r.Course.ID != item.CourseID {
			return JCourseReview{}, false
		}
		item.CourseName = shared.CleanField(r.Course.Name)
		if r.Course.MainTeacher != nil {
			item.Teacher = shared.CleanField(r.Course.MainTeacher.Name)
		}
	}
	item.LikeCount = r.Vote.Likes
	item.Semester = shared.CleanField(item.Semester)
	item.Score = shared.CleanField(item.Score)
	item.Content = shared.CleanText(item.Content, limit)
	item.CreatedAt = shared.CleanField(item.CreatedAt)
	item.UpdatedAt = shared.CleanField(item.UpdatedAt)
	item.URL = fmt.Sprintf("%s/course/%d", jcourseOrigin, item.CourseID)
	return item, true
}

func (r JCourseReview) text() string {
	line := fmt.Sprintf("[点评 %d · 课程 %d]  %s  %s  %s  %v 星", r.ID, r.CourseID, r.CourseName, r.Teacher, r.Semester, r.Rating)
	if r.Score != "" {
		line += "  自报成绩 " + r.Score
	}
	if r.LikeCount != nil {
		line += fmt.Sprintf("  %d 人赞同", *r.LikeCount)
	}
	if r.CreatedAt != "" {
		line += "  发布 " + shared.LocalTime(r.CreatedAt)
	}
	if r.UpdatedAt != "" && r.UpdatedAt != r.CreatedAt {
		line += "  更新 " + shared.LocalTime(r.UpdatedAt)
	}
	return line + "\n" + r.Content + "\n" + r.URL
}

func (c *Client) ListJCourseReviews(ctx context.Context, q JCourseReviewsQuery) (JCourseListPage[JCourseReview], string, error) {
	if q.Course <= 0 {
		return JCourseListPage[JCourseReview]{}, "", core.NewFailure(core.ErrUsage)
	}
	return c.jcourseReviews(ctx, q.JCourseReviewSearch, q.Course, false)
}

func (c *Client) SearchJCourseReviews(ctx context.Context, q JCourseFeedQuery) (JCourseListPage[JCourseReview], string, error) {
	out, text, err := c.jcourseReviews(ctx, q.JCourseReviewSearch, 0, q.FollowedOnly)
	if err != nil {
		return JCourseListPage[JCourseReview]{}, "", err
	}
	if q.FollowedOnly {
		return out, "仅显示本人关注课程的点评。\n" + text, nil
	}
	return out, "社区全站搜索会排除当前账号已忽略的课程。\n" + text, nil
}

func (c *Client) jcourseReviews(ctx context.Context, q JCourseReviewSearch, course int, followed bool) (JCourseListPage[JCourseReview], string, error) {
	path := "review"
	if course > 0 {
		path = fmt.Sprintf("course/%d/review", course)
	} else if followed {
		path = "review/followed"
	}
	filters, err := q.filters()
	if err != nil {
		return JCourseListPage[JCourseReview]{}, "", err
	}
	p, err := jcourseListPage[rawJCourseReview](ctx, c, path, q.Query, q.Page, q.Limit, filters)
	if err != nil {
		return JCourseListPage[JCourseReview]{}, "", err
	}
	return q.projectPage(p, course)
}

func (q JCourseReviewSearch) filters() (url.Values, error) {
	switch q.OrderBy {
	case "", "like_count", "created_at", "updated_at", "rating":
	default:
		return nil, core.NewFailure(core.ErrUsage)
	}
	filters := url.Values{"semester": {q.Semester}, "order_by": {q.OrderBy}}
	if q.Rating != nil {
		if *q.Rating < 1 || *q.Rating > 5 {
			return nil, core.NewFailure(core.ErrUsage)
		}
		filters.Set("rating", strconv.Itoa(*q.Rating))
	}
	if q.Ascend {
		filters.Set("ascend", "1")
	}
	return filters, nil
}

func (q JCourseReviewSearch) projectPage(p JCourseListPage[rawJCourseReview], course int) (JCourseListPage[JCourseReview], string, error) {
	out := JCourseListPage[JCourseReview]{Total: p.Total, NextPage: p.NextPage, Items: []JCourseReview{}}
	for _, r := range p.Items {
		item, ok := r.project(4000)
		if !ok || (course > 0 && item.CourseID != course) || (q.Rating != nil && item.Rating != float64(*q.Rating)) ||
			(q.Semester != "" && strings.TrimSpace(q.Semester) != item.Semester) {
			return JCourseListPage[JCourseReview]{}, "", core.NewFailure(core.ErrResponse)
		}
		out.Items = append(out.Items, item)
	}
	return out, shared.FormatRows(out.Items, out.NextPage, JCourseReview.text), nil
}

func (c *Client) GetJCourseReview(ctx context.Context, q JCourseReviewQuery) (*JCourseReview, string, error) {
	if q.ID <= 0 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	item, err := core.WithCredential(ctx, c.Store, core.ServiceJCourse, core.ValidateToken, func(key, _ string) (*JCourseReview, error) {
		body, err := c.jcourseGet(ctx, key, fmt.Sprintf("review/%d", q.ID), nil)
		if err != nil {
			return nil, err
		}
		var raw rawJCourseReview
		if json.Unmarshal(body, &raw) != nil || raw.ID != q.ID {
			return nil, core.NewFailure(core.ErrResponse)
		}
		it, ok := raw.project(12000)
		if !ok {
			return nil, core.NewFailure(core.ErrResponse)
		}
		return &it, nil
	})
	if err != nil {
		return nil, "", err
	}
	return item, item.text(), nil
}
