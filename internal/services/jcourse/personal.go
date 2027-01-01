package jcourse

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

// Resolve the owner and read one list using the same credential snapshot.
// Never accept a user ID from the caller, or send one back in the result.
func (c *Client) getMine(ctx context.Context, kind string, params url.Values) ([]byte, error) {
	return core.WithCredential(ctx, c.Store, core.ServiceJCourse, core.ValidateToken, func(key, _ string) ([]byte, error) {
		uid, err := c.currentUserID(ctx, key)
		if err != nil {
			return nil, err
		}
		return c.jcourseGet(ctx, key, fmt.Sprintf("user/%d/%s", uid, kind), params)
	})
}

func (c *Client) MyReviews(ctx context.Context, q JCourseReviewSearch) (JCourseListPage[JCourseReview], string, error) {
	filters, err := q.filters()
	if err != nil {
		return JCourseListPage[JCourseReview]{}, "", err
	}
	params, err := pageParams(q.Query, q.Page, q.Limit, filters)
	if err != nil {
		return JCourseListPage[JCourseReview]{}, "", err
	}
	body, err := c.getMine(ctx, "review", params)
	if err != nil {
		return JCourseListPage[JCourseReview]{}, "", err
	}
	page, err := decodePage[rawJCourseReview](body, params)
	if err != nil {
		return JCourseListPage[JCourseReview]{}, "", err
	}
	out, text, err := q.projectPage(page, 0)
	if err != nil {
		return JCourseListPage[JCourseReview]{}, "", err
	}
	return out, "选课社区本人发布的点评。\n" + text, nil
}

type PointsQuery struct {
	Page  *int `json:"page,omitempty" jsonschema:"页码 1 至 10000，默认 1。"`
	Limit *int `json:"limit,omitempty" jsonschema:"每页 1 至 50 条，默认 10。"`
}

type PointRecord struct {
	Reason      string `json:"reason"`
	Amount      int    `json:"amount"`
	Description string `json:"description,omitempty"`
	CreatedAt   string `json:"createdAt,omitempty"`
}

type PointsPage struct {
	Balance     int           `json:"balance"`
	RecordTotal int           `json:"recordTotal"`
	NextPage    *int          `json:"nextPage"`
	Items       []PointRecord `json:"items"`
}

type rawPointRecord struct {
	Reason      string `json:"reason"`
	Amount      *int   `json:"amount"`
	Description string `json:"description"`
	CreatedAt   string `json:"created_at"`
}

func (c *Client) MyPoints(ctx context.Context, q PointsQuery) (*PointsPage, string, error) {
	var page, limit int
	if q.Page != nil {
		page = *q.Page
		if page < 1 {
			return nil, "", core.NewFailure(core.ErrUsage)
		}
	}
	if q.Limit != nil {
		limit = *q.Limit
		if limit < 1 {
			return nil, "", core.NewFailure(core.ErrUsage)
		}
	}
	params, err := pageParams("", page, limit, nil)
	if err != nil {
		return nil, "", err
	}
	body, err := c.getMine(ctx, "point", params)
	if err != nil {
		return nil, "", err
	}
	var response struct {
		Total   *int            `json:"total"`
		Records json.RawMessage `json:"records"`
	}
	if json.Unmarshal(body, &response) != nil || response.Total == nil {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	records, err := decodePage[rawPointRecord](response.Records, params)
	if err != nil {
		return nil, "", err
	}
	out := &PointsPage{Balance: *response.Total, RecordTotal: records.Total, NextPage: records.NextPage, Items: []PointRecord{}}
	for _, row := range records.Items {
		reason := shared.CleanField(row.Reason)
		if reason == "" || row.Amount == nil {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		out.Items = append(out.Items, PointRecord{
			Reason: reason, Amount: *row.Amount, Description: shared.CleanField(row.Description), CreatedAt: shared.CleanField(row.CreatedAt),
		})
	}
	title := fmt.Sprintf("选课社区当前积分 %d（共 %d 条变动记录）。\n", out.Balance, out.RecordTotal)
	if out.RecordTotal == 0 {
		return out, title + "暂无积分变动记录。", nil
	}
	text := shared.FormatRows(out.Items, out.NextPage, func(item PointRecord) string {
		line := fmt.Sprintf("%+d  %s", item.Amount, item.Reason)
		if item.Description != "" {
			line += "  " + item.Description
		}
		if item.CreatedAt != "" {
			line += "  " + shared.LocalTime(item.CreatedAt)
		}
		return line
	})
	return out, title + text, nil
}
