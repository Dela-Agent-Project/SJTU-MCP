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

const shareOrigin = "https://share.dyweb.sjtu.cn"
const shareAPI = "https://api-v2.share.dyweb.sjtu.cn/api/v1/"

// Share uses its own Auth header. A redirect must never receive this token.
func (c *Client) shareGet(ctx context.Context, token, path string, params url.Values, dest any) error {
	u, _ := url.Parse(shareAPI + path)
	u.RawQuery = params.Encode()
	client := core.NewManualHTTPClient()
	client.Transport = c.httpClient().Transport
	body, _, err := (&Client{HTTP: client}).GetJSON(ctx, u, map[string]string{"Auth": token})
	if err != nil {
		return err
	}
	var env struct {
		Code    int             `json:"code"`
		Success bool            `json:"success"`
		Data    json.RawMessage `json:"data"`
	}
	if json.Unmarshal(body, &env) != nil {
		return core.NewFailure(core.ErrResponse)
	}
	switch env.Code {
	case 401:
		return core.NewFailure(core.ErrExpired)
	case 403:
		return core.NewFailure(core.ErrDenied)
	case 404:
		return core.NewFailure(core.ErrNotFound)
	case 429:
		return core.NewFailure(core.ErrRateLimit)
	}
	if !env.Success || env.Code != 200 || string(env.Data) == "null" || json.Unmarshal(env.Data, dest) != nil {
		return core.NewFailure(core.ErrResponse)
	}
	return nil
}

func (c *Client) checkShare(ctx context.Context, token string) error {
	var types []struct {
		ID int `json:"id"`
	}
	if err := c.shareGet(ctx, token, "material-type", nil, &types); err != nil {
		return err
	}
	if len(types) == 0 || types[0].ID <= 0 {
		return core.NewFailure(core.ErrResponse)
	}
	return nil
}

type ShareCourseQuery struct {
	Query string `json:"query" jsonschema:"发往传承交大的课程名或课号关键词，建议用完整名称。"`
}
type ShareCourse struct {
	ID            int    `json:"id"`
	Name          string `json:"name"`
	Code          string `json:"code,omitempty"`
	ReportedCount *int   `json:"reportedCount,omitempty"`
	Deprecated    bool   `json:"deprecated,omitempty"`
	URL           string `json:"url"`
}
type ShareCourses struct {
	Items             []ShareCourse `json:"items"`
	PossiblyTruncated bool          `json:"possiblyTruncated"`
}

func (c *Client) SearchShareCourses(ctx context.Context, q ShareCourseQuery) (*ShareCourses, string, error) {
	keyword, err := ValidateKeyword(q.Query)
	if err != nil {
		return nil, "", err
	}
	out, err := core.WithCredential(ctx, c.Store, core.ServiceShare, core.ValidateToken, func(token, _ string) (*ShareCourses, error) {
		var rows []struct {
			ID         int    `json:"id"`
			Code       string `json:"code"`
			Name       string `json:"name"`
			Count      *int   `json:"material_count"`
			Deprecated bool   `json:"is_deprecated"`
		}
		if err := c.shareGet(ctx, token, "prompt/course", url.Values{"keyword": {keyword}}, &rows); err != nil {
			return nil, err
		}
		result := &ShareCourses{Items: []ShareCourse{}, PossiblyTruncated: len(rows) >= 50}
		for _, r := range rows[:min(len(rows), 50)] {
			item := ShareCourse{ID: r.ID, Name: CleanField(r.Name), Code: CleanField(r.Code), ReportedCount: r.Count, Deprecated: r.Deprecated, URL: fmt.Sprintf("%s/course/%d", shareOrigin, r.ID)}
			if item.ID <= 0 || item.Name == "" || r.Count != nil && *r.Count < 0 {
				return nil, core.NewFailure(core.ErrResponse)
			}
			result.Items = append(result.Items, item)
		}
		return result, nil
	})
	if err != nil {
		return nil, "", err
	}
	text := FormatRows(out.Items, nil, func(s ShareCourse) string {
		line := fmt.Sprintf("#%d %s %s", s.ID, s.Code, s.Name)
		if s.Deprecated {
			line += "（旧课程）"
		}
		if s.ReportedCount != nil {
			line += fmt.Sprintf("  站点标注 %d 份资料", *s.ReportedCount)
		}
		return line + "\n" + s.URL
	})
	if out.PossiblyTruncated {
		text += "\n已达 50 条上限，可能还有其他课程。请缩小关键词范围。"
	}
	return out, text, nil
}

type ShareMaterialsQuery struct {
	Course     int    `json:"course" jsonschema:"search_sjtu_share_courses 返回的传承交大课程编号，区别于 Canvas 编号。"`
	Query      string `json:"query,omitempty" jsonschema:"按资料名、类型或教师姓名在本机筛选。"`
	Class      *int   `json:"class,omitempty" jsonschema:"仅列指定班级的归档资料，与 unarchived 互斥。"`
	Unarchived bool   `json:"unarchived,omitempty" jsonschema:"只看未归档资料。"`
	Page       *int   `json:"page,omitempty" jsonschema:"本机分页，从 1 开始，每页 20 份。"`
}
type ShareMaterial struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	Class     int    `json:"class,omitempty"`
	Teacher   string `json:"teacher,omitempty"`
	Type      string `json:"type,omitempty"`
	Points    *int   `json:"points,omitempty"`
	Bytes     *int64 `json:"bytes,omitempty"`
	Purchased *bool  `json:"purchased,omitempty"`
	Mine      *bool  `json:"mine,omitempty"`
	URL       string `json:"url"`
}
type ShareMaterials struct {
	Course   int             `json:"course"`
	Total    int             `json:"total"`
	Page     int             `json:"page"`
	NextPage *int            `json:"nextPage,omitempty"`
	Items    []ShareMaterial `json:"items"`
}

type rawShareMaterial struct {
	ID       int    `json:"id"`
	CourseID int    `json:"course_id"`
	ClassID  int    `json:"class_id"`
	Name     string `json:"name"`
	Type     struct {
		Name string `json:"name"`
	} `json:"material_type"`
	Points    *int   `json:"points"`
	Size      *int64 `json:"size"`
	Purchased *bool  `json:"has_purchased"`
	Mine      *bool  `json:"is_mine"`
}

type shareGroup struct {
	ID      int `json:"id"`
	Teacher struct {
		Name string `json:"name"`
	} `json:"teacher"`
	Materials []rawShareMaterial `json:"materials"`
}

func (c *Client) ListShareMaterials(ctx context.Context, q ShareMaterialsQuery) (*ShareMaterials, string, error) {
	const size = 20
	if q.Course <= 0 || q.Class != nil && (*q.Class <= 0 || q.Unarchived) || q.Page != nil && *q.Page <= 0 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	page := 1
	if q.Page != nil {
		page = *q.Page
	}
	_, needle, err := pageFilter(q.Query, page)
	if err != nil {
		return nil, "", err
	}
	out, err := core.WithCredential(ctx, c.Store, core.ServiceShare, core.ValidateToken, func(token, _ string) (*ShareMaterials, error) {
		var raw struct {
			Classes    []shareGroup       `json:"classes"`
			Unarchived []rawShareMaterial `json:"unarchived"`
		}
		if err := c.shareGet(ctx, token, "material", url.Values{"course_id": {strconv.Itoa(q.Course)}}, &raw); err != nil {
			return nil, err
		}
		if raw.Classes == nil && raw.Unarchived == nil {
			return nil, core.NewFailure(core.ErrResponse)
		}
		result := &ShareMaterials{Course: q.Course, Page: page, Items: []ShareMaterial{}}
		seen := make(map[int]bool)
		// Prefer a real class if a record is also present in unarchived.
		groups := append(raw.Classes, shareGroup{Materials: raw.Unarchived})
		for i, group := range groups {
			if i < len(raw.Classes) && group.ID <= 0 {
				return nil, core.NewFailure(core.ErrResponse)
			}
			if q.Class != nil && group.ID != *q.Class || q.Unarchived && group.ID != 0 {
				continue
			}
			teacher := CleanField(group.Teacher.Name)
			for _, m := range group.Materials {
				if m.ID <= 0 || m.CourseID != 0 && m.CourseID != q.Course || m.ClassID != 0 && group.ID != 0 && group.ID != m.ClassID || m.Points != nil && *m.Points < 0 || m.Size != nil && *m.Size < 0 {
					return nil, core.NewFailure(core.ErrResponse)
				}
				item := ShareMaterial{ID: m.ID, Name: CleanField(m.Name), Class: group.ID, Teacher: teacher, Type: CleanField(m.Type.Name), Points: m.Points, Bytes: m.Size, Purchased: m.Purchased, Mine: m.Mine}
				if item.Name == "" {
					return nil, core.NewFailure(core.ErrResponse)
				}
				if seen[m.ID] || needle != "" && !strings.Contains(NormalizeSearch(item.Name+" "+teacher+" "+item.Type), needle) {
					continue
				}
				seen[m.ID] = true
				result.Total++
				if result.Total <= (page-1)*size || result.Total > page*size {
					continue
				}
				path := fmt.Sprintf("%s/course/%d", shareOrigin, q.Course)
				if group.ID > 0 {
					path += fmt.Sprintf("/class/%d", group.ID)
				}
				item.URL = fmt.Sprintf("%s/material/%d", path, m.ID)
				result.Items = append(result.Items, item)
			}
		}
		if result.Total > page*size {
			result.NextPage = new(page + 1)
		}
		return result, nil
	})
	if err != nil {
		return nil, "", err
	}
	text := FormatRows(out.Items, out.NextPage, func(item ShareMaterial) string {
		bucket := "未归档"
		if item.Class != 0 {
			bucket = fmt.Sprintf("班级 #%d %s", item.Class, item.Teacher)
		}
		price := "积分未注明"
		if item.Points != nil {
			price = fmt.Sprintf("标价 %d 积分", *item.Points)
		}
		if item.Mine != nil && *item.Mine {
			price += " · 本人上传"
		} else if item.Purchased != nil && *item.Purchased {
			price += " · 已兑换"
		}
		return fmt.Sprintf("#%d %s  %s  %s  %s\n%s", item.ID, item.Name, item.Type, bucket, price, item.URL)
	})
	return out, fmt.Sprintf("传承交大 · 本次匹配 %d 份。仅列资料，兑换可能消耗积分，请在原页确认。\n%s", out.Total, text), nil
}
