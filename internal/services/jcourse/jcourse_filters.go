package jcourse

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

type JCourseFiltersQuery struct {
	Scope  string `json:"scope,omitempty" jsonschema:"courses 课程（默认），teachers 教师，reviews 单门课点评。"`
	Course *int   `json:"course,omitempty" jsonschema:"仅 reviews 要求传选课社区的课程编号。"`
	Query  string `json:"query,omitempty" jsonschema:"在本机筛选栏目或可选值，例如 学分、计算机、职称。留空列出全部。"`
}

type JCourseFilterOption struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type JCourseFilterGroup struct {
	Name      string                `json:"name"`
	Parameter string                `json:"parameter,omitempty"`
	Options   []JCourseFilterOption `json:"options"`
}

type JCourseFilters struct {
	Scope  string               `json:"scope"`
	Groups []JCourseFilterGroup `json:"groups"`
	Note   string               `json:"note"`
}

func (c *Client) JCourseFilters(ctx context.Context, q JCourseFiltersQuery) (*JCourseFilters, string, error) {
	if q.Scope == "" {
		q.Scope = "courses"
	}
	if (q.Scope == "reviews") != (q.Course != nil) || (q.Course != nil && *q.Course <= 0) {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	filter := ""
	if q.Query != "" {
		keyword, err := shared.ValidateKeyword(q.Query)
		if err != nil {
			return nil, "", err
		}
		filter = shared.NormalizeSearch(keyword)
	}
	type field struct{ key, name, param string }
	path := "course/filter"
	fields := []field{{"departments", "开课院系", "department"}, {"credits", "学分", "credit"}, {"languages", "授课语言", "language"}, {"categories", "课程类别", "categories"}, {"target_years", "面向年级", "targetYears"}, {"semesters", "历史开课学期", ""}}
	note := "数字表示社区收录的课程数。历史开课学期仅供参考，不能据此确定本学期是否开课。"
	switch q.Scope {
	case "courses":
	case "teachers":
		path = "teacher/filter"
		fields = []field{{"departments", "教师院系", "department"}, {"titles", "职称", "title"}}
		note = "数字表示社区收录的教师数。"
	case "reviews":
		path = fmt.Sprintf("course/%d/review/filter", *q.Course)
		fields = []field{{"semesters", "点评学期", "semester"}, {"ratings", "星级", "rating"}}
		note = "数字表示该课程的点评条数。未标明学期的点评只计入星级统计。"
	default:
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	out, err := core.WithCredential(ctx, c.Store, core.ServiceJCourse, core.ValidateToken, func(key, _ string) (*JCourseFilters, error) {
		body, err := c.jcourseGet(ctx, key, path, nil)
		if err != nil {
			return nil, err
		}
		var raw map[string]json.RawMessage
		if json.Unmarshal(body, &raw) != nil {
			return nil, core.NewFailure(core.ErrResponse)
		}
		p := &JCourseFilters{Scope: q.Scope, Groups: []JCourseFilterGroup{}, Note: note}
		for _, f := range fields {
			var options []JCourseFilterOption
			if json.Unmarshal(raw[f.key], &options) != nil || len(options) > 2000 {
				return nil, core.NewFailure(core.ErrResponse)
			}
			group := JCourseFilterGroup{Name: f.name, Parameter: f.param}
			matchGroup := strings.Contains(shared.NormalizeSearch(f.name+" "+f.param), filter)
			for _, item := range options {
				item.Name = shared.CleanField(item.Name)
				if item.Count < 0 {
					return nil, core.NewFailure(core.ErrResponse)
				}
				if item.Name != "" && (matchGroup || strings.Contains(shared.NormalizeSearch(item.Name), filter)) {
					group.Options = append(group.Options, item)
				}
			}
			if len(group.Options) > 0 {
				p.Groups = append(p.Groups, group)
			}
		}
		return p, nil
	})
	if err != nil {
		return nil, "", err
	}
	text := shared.FormatRows(out.Groups, nil, func(g JCourseFilterGroup) string {
		names := make([]string, 0, len(g.Options))
		for _, item := range g.Options {
			names = append(names, fmt.Sprintf("%s（%d）", item.Name, item.Count))
		}
		return g.Name + "  " + strings.Join(names, "、")
	})
	return out, out.Note + "\n" + text, nil
}
