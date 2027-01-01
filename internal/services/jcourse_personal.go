package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

// JCourseMyReviewsQuery filters list_my_jcourse_reviews.
type JCourseMyReviewsQuery struct {
	JCourseReviewSearch
}

// JCoursePointsQuery paginates get_my_jcourse_points.
type JCoursePointsQuery struct {
	Page  *int `json:"page,omitempty" jsonschema:"页码 1 至 10000，默认 1。"`
	Limit *int `json:"limit,omitempty" jsonschema:"每页 1 至 50 条，默认 10 条。"`
}

// JCoursePointRecord is a projected point transaction from course.sjtu.plus.
type JCoursePointRecord struct {
	Reason      string `json:"reason"`
	Amount      int    `json:"amount"`
	Description string `json:"description,omitempty"`
	CreatedAt   string `json:"createdAt,omitempty"`
}

// JCoursePointsPage holds the current point balance and paginated point history.
type JCoursePointsPage struct {
	Balance     int                  `json:"balance"`
	RecordTotal int                  `json:"recordTotal"`
	NextPage    *int                 `json:"nextPage"`
	Items       []JCoursePointRecord `json:"items"`
}

// jcourseCurrentUserID resolves the numeric user ID needed for /api/user/{id}/*
// endpoints. The caller must not expose the ID, username, email, or role.
func (c *Client) jcourseCurrentUserID(ctx context.Context, key string) (int, error) {
	body, err := c.jcourseGet(ctx, key, "auth/me", nil)
	if err != nil {
		return 0, err
	}
	var me struct {
		ID       int    `json:"id"`
		Username string `json:"username"`
	}
	if err := json.Unmarshal(body, &me); err != nil || me.ID <= 0 || me.Username == "" {
		return 0, core.NewFailure(core.ErrResponse)
	}
	return me.ID, nil
}

// ListMyJCourseReviews lists reviews authored by the currently authenticated jCourse user.
func (c *Client) ListMyJCourseReviews(ctx context.Context, q JCourseMyReviewsQuery) (JCourseListPage[JCourseReview], string, error) {
	switch q.OrderBy {
	case "", "like_count", "created_at", "updated_at", "rating":
	default:
		return JCourseListPage[JCourseReview]{}, "", core.NewFailure(core.ErrUsage)
	}
	page, err := ValidatePage(q.Page)
	if err != nil {
		return JCourseListPage[JCourseReview]{}, "", err
	}
	limit, err := ValidateLimit(q.Limit, 10, 50)
	if err != nil {
		return JCourseListPage[JCourseReview]{}, "", err
	}
	params := url.Values{
		"page":      {strconv.Itoa(page)},
		"page_size": {strconv.Itoa(limit)},
	}
	if q.Query != "" {
		kw, kwErr := ValidateKeyword(q.Query)
		if kwErr != nil {
			return JCourseListPage[JCourseReview]{}, "", kwErr
		}
		params.Set("q", kw)
	}
	if q.Semester != "" {
		sem, semErr := ValidateKeyword(q.Semester)
		if semErr != nil {
			return JCourseListPage[JCourseReview]{}, "", semErr
		}
		params.Set("semester", sem)
	}
	if q.OrderBy != "" {
		params.Set("order_by", q.OrderBy)
	}
	if q.Rating != nil {
		if *q.Rating < 1 || *q.Rating > 5 {
			return JCourseListPage[JCourseReview]{}, "", core.NewFailure(core.ErrUsage)
		}
		params.Set("rating", strconv.Itoa(*q.Rating))
	}
	if q.Ascend {
		params.Set("ascend", "1")
	}

	out, err := core.WithCredential(ctx, c.Store, core.ServiceJCourse, core.ValidateToken, func(key, _ string) (JCourseListPage[JCourseReview], error) {
		uid, err := c.jcourseCurrentUserID(ctx, key)
		if err != nil {
			return JCourseListPage[JCourseReview]{}, err
		}
		body, err := c.jcourseGet(ctx, key, fmt.Sprintf("user/%d/review", uid), params)
		if err != nil {
			return JCourseListPage[JCourseReview]{}, err
		}
		var env struct {
			Items    json.RawMessage `json:"items"`
			Total    *int            `json:"total"`
			Page     *int            `json:"page"`
			PageSize *int            `json:"page_size"`
		}
		if err := json.Unmarshal(body, &env); err != nil ||
			env.Total == nil || *env.Total < 0 ||
			env.Page == nil || *env.Page != page ||
			env.PageSize == nil || *env.PageSize != limit ||
			len(env.Items) == 0 || env.Items[0] != '[' {
			return JCourseListPage[JCourseReview]{}, core.NewFailure(core.ErrResponse)
		}
		var rawItems []rawJCourseReview
		if err := json.Unmarshal(env.Items, &rawItems); err != nil || len(rawItems) > limit || len(rawItems) > *env.Total {
			return JCourseListPage[JCourseReview]{}, core.NewFailure(core.ErrResponse)
		}
		items := make([]JCourseReview, 0, len(rawItems))
		for _, r := range rawItems {
			item, ok := r.project(4000)
			if !ok || (q.Rating != nil && item.Rating != float64(*q.Rating)) ||
				(q.Semester != "" && strings.TrimSpace(q.Semester) != item.Semester) {
				return JCourseListPage[JCourseReview]{}, core.NewFailure(core.ErrResponse)
			}
			items = append(items, item)
		}
		var nextPage *int
		if (*env.Page)*(*env.PageSize) < *env.Total {
			n := page + 1
			nextPage = &n
		}
		return JCourseListPage[JCourseReview]{Items: items, Total: *env.Total, NextPage: nextPage}, nil
	})
	if err != nil {
		return JCourseListPage[JCourseReview]{}, "", err
	}
	return out, "选课社区本人发布的点评。\n" + FormatRows(out.Items, out.NextPage, JCourseReview.text), nil
}

// GetMyJCoursePoints fetches the authenticated user's jCourse point balance and paginated point records.
func (c *Client) GetMyJCoursePoints(ctx context.Context, q JCoursePointsQuery) (*JCoursePointsPage, string, error) {
	page, limit := 1, 10
	if q.Page != nil {
		page = *q.Page
	}
	if q.Limit != nil {
		limit = *q.Limit
	}
	if page < 1 || page > 10000 || limit < 1 || limit > 50 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	params := url.Values{
		"page":      {strconv.Itoa(page)},
		"page_size": {strconv.Itoa(limit)},
	}
	out, err := core.WithCredential(ctx, c.Store, core.ServiceJCourse, core.ValidateToken, func(key, _ string) (*JCoursePointsPage, error) {
		uid, err := c.jcourseCurrentUserID(ctx, key)
		if err != nil {
			return nil, err
		}
		body, err := c.jcourseGet(ctx, key, fmt.Sprintf("user/%d/point", uid), params)
		if err != nil {
			return nil, err
		}
		var raw struct {
			Total   *int `json:"total"`
			Records *struct {
				Items    json.RawMessage `json:"items"`
				Total    *int            `json:"total"`
				Page     *int            `json:"page"`
				PageSize *int            `json:"page_size"`
			} `json:"records"`
		}
		if err := json.Unmarshal(body, &raw); err != nil ||
			raw.Total == nil || raw.Records == nil ||
			raw.Records.Total == nil || *raw.Records.Total < 0 ||
			raw.Records.Page == nil || *raw.Records.Page != page ||
			raw.Records.PageSize == nil || *raw.Records.PageSize != limit ||
			len(raw.Records.Items) == 0 || raw.Records.Items[0] != '[' {
			return nil, core.NewFailure(core.ErrResponse)
		}
		var rawRecords []struct {
			Reason      string `json:"reason"`
			Amount      *int   `json:"amount"`
			Description string `json:"description"`
			CreatedAt   string `json:"created_at"`
		}
		if err := json.Unmarshal(raw.Records.Items, &rawRecords); err != nil || len(rawRecords) > limit || len(rawRecords) > *raw.Records.Total {
			return nil, core.NewFailure(core.ErrResponse)
		}
		items := make([]JCoursePointRecord, 0, len(rawRecords))
		for _, r := range rawRecords {
			reason := CleanField(r.Reason)
			if reason == "" || r.Amount == nil {
				return nil, core.NewFailure(core.ErrResponse)
			}
			items = append(items, JCoursePointRecord{
				Reason:      reason,
				Amount:      *r.Amount,
				Description: CleanField(r.Description),
				CreatedAt:   CleanField(r.CreatedAt),
			})
		}
		var nextPage *int
		if (*raw.Records.Page)*(*raw.Records.PageSize) < *raw.Records.Total {
			n := page + 1
			nextPage = &n
		}
		return &JCoursePointsPage{
			Balance:     *raw.Total,
			RecordTotal: *raw.Records.Total,
			NextPage:    nextPage,
			Items:       items,
		}, nil
	})
	if err != nil {
		return nil, "", err
	}
	header := fmt.Sprintf("选课社区当前积分 %d（共 %d 条变动记录）。", out.Balance, out.RecordTotal)
	if len(out.Items) == 0 {
		return out, header + "\n暂无积分变动记录。", nil
	}
	text := FormatRows(out.Items, out.NextPage, func(item JCoursePointRecord) string {
		sign := strconv.Itoa(item.Amount)
		if item.Amount > 0 {
			sign = "+" + sign
		}
		line := fmt.Sprintf("%s  %s", sign, item.Reason)
		if item.Description != "" {
			line += "  " + item.Description
		}
		if item.CreatedAt != "" {
			line += "  " + LocalTime(item.CreatedAt)
		}
		return line
	})
	return out, header + "\n" + text, nil
}
