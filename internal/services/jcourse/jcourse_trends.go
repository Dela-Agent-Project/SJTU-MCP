package jcourse

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

type JCourseHotQuery struct {
	Period string `json:"period,omitempty" jsonschema:"week 本周（默认），month 本月。按上海时间划分自然周和月。"`
	Limit  *int   `json:"limit,omitempty" jsonschema:"榜单条数，1 至 50，默认 5。"`
}

type JCourseHotItem struct {
	Course        JCourseSummary `json:"course"`
	ActivityScore int64          `json:"activityScore"`
}

type JCourseHotList struct {
	Period    string           `json:"period"`
	PeriodKey string           `json:"periodKey"`
	Items     []JCourseHotItem `json:"items"`
	Note      string           `json:"note"`
}

var hotPeriodKey = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}$`)

func (c *Client) JCourseHot(ctx context.Context, q JCourseHotQuery) (*JCourseHotList, string, error) {
	if q.Period == "" {
		q.Period = "week"
	}
	limit := 5
	if q.Limit != nil {
		limit = *q.Limit
	}
	if (q.Period != "week" && q.Period != "month") || limit < 1 || limit > 50 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	out, err := core.WithCredential(ctx, c.Store, core.ServiceJCourse, core.ValidateToken, func(key, _ string) (*JCourseHotList, error) {
		body, err := c.jcourseGet(ctx, key, "course/hot", url.Values{"period": {q.Period}, "limit": {strconv.Itoa(limit)}})
		if err != nil {
			return nil, err
		}
		var raw struct {
			Period    string `json:"period"`
			PeriodKey string `json:"period_key"`
			Items     []struct {
				Course rawJCourseCourse `json:"course"`
				Score  *int64           `json:"score"`
			} `json:"items"`
		}
		if json.Unmarshal(body, &raw) != nil || raw.Period != q.Period || !hotPeriodKey.MatchString(raw.PeriodKey) || raw.Items == nil || len(raw.Items) > limit {
			return nil, core.NewFailure(core.ErrResponse)
		}
		number, _ := strconv.Atoi(raw.PeriodKey[5:])
		if number < 1 || number > 53 || (q.Period == "month" && number > 12) {
			return nil, core.NewFailure(core.ErrResponse)
		}
		p := &JCourseHotList{Period: raw.Period, PeriodKey: raw.PeriodKey, Items: []JCourseHotItem{}, Note: "活跃分反映点评与投票活动。课程评分和评价条数另列，选课请同时查看开课学期和具体点评。"}
		seen := map[int]bool{}
		for _, row := range raw.Items {
			it, ok := toJCourseSummary(row.Course)
			if !ok || seen[it.ID] || it.Name == "" || row.Score == nil || it.Count < 0 ||
				(it.Count > 0 && (it.Average == nil || *it.Average < 1 || *it.Average > 5)) {
				return nil, core.NewFailure(core.ErrResponse)
			}
			seen[it.ID] = true
			p.Items = append(p.Items, JCourseHotItem{Course: it, ActivityScore: *row.Score})
		}
		return p, nil
	})
	if err != nil {
		return nil, "", err
	}
	label := "周榜（年-周）"
	if out.Period == "month" {
		label = "月榜（年-月）"
	}
	text := shared.FormatRows(out.Items, nil, func(it JCourseHotItem) string {
		return fmt.Sprintf("活跃分 %d  %s\n%s", it.ActivityScore, jcourseLine(it.Course), it.Course.URL)
	})
	return out, fmt.Sprintf("%s %s  %s\n%s", label, out.PeriodKey, out.Note, text), nil
}

type JCourseSemesterRating struct {
	Semester string  `json:"semester"`
	Average  float64 `json:"average"`
	Count    int     `json:"count"`
}

type JCourseReviewTrend struct {
	Course int                     `json:"course"`
	Items  []JCourseSemesterRating `json:"items"`
	Note   string                  `json:"note"`
	URL    string                  `json:"url"`
}

func (c *Client) JCourseTrend(ctx context.Context, id int) (*JCourseReviewTrend, string, error) {
	if id <= 0 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	out, err := core.WithCredential(ctx, c.Store, core.ServiceJCourse, core.ValidateToken, func(key, _ string) (*JCourseReviewTrend, error) {
		body, err := c.jcourseGet(ctx, key, fmt.Sprintf("course/%d/review/trend", id), nil)
		if err != nil {
			return nil, err
		}
		var rows []struct {
			Semester string  `json:"semester"`
			Average  float64 `json:"avg"`
			Count    int     `json:"count"`
		}
		if json.Unmarshal(body, &rows) != nil || len(rows) > 500 {
			return nil, core.NewFailure(core.ErrResponse)
		}
		p := &JCourseReviewTrend{Course: id, Items: []JCourseSemesterRating{}, Note: "均分为社区五星评价，仅统计标明学期的点评。条数少的学期请结合原文判断。", URL: fmt.Sprintf("%s/course/%d", jcourseOrigin, id)}
		seen := map[string]bool{}
		for _, row := range rows {
			s := shared.CleanField(row.Semester)
			if s == "" || seen[s] || row.Average < 1 || row.Average > 5 || row.Count <= 0 {
				return nil, core.NewFailure(core.ErrResponse)
			}
			seen[s] = true
			p.Items = append(p.Items, JCourseSemesterRating{Semester: s, Average: row.Average, Count: row.Count})
		}
		if len(p.Items) == 0 {
			p.Note = "未返回分学期评价。请核对课程编号，部分点评可能没有标明学期。"
		}
		return p, nil
	})
	if err != nil {
		return nil, "", err
	}
	text := shared.FormatRows(out.Items, nil, func(r JCourseSemesterRating) string {
		return fmt.Sprintf("%s  %.2f / 5（%d 条）", r.Semester, r.Average, r.Count)
	})
	return out, out.Note + "\n" + text + "\n" + out.URL, nil
}
