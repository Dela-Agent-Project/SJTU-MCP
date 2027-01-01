package share

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

// ShareOrigin is the website that completes jAccount login. The API is separate.
const ShareOrigin = "https://share.dyweb.sjtu.cn"
const shareAPI = "https://api-v2.share.dyweb.sjtu.cn/api/v1/"

// Share uses its own Auth header. A redirect must never receive this token.
func (c *Client) shareGet(ctx context.Context, token, path string, params url.Values, dest any) error {
	u, _ := url.Parse(shareAPI + path)
	u.RawQuery = params.Encode()
	client := core.NewManualHTTPClient()
	client.Transport = c.HTTPClient().Transport
	body, _, err := (&Client{Session: account.Session{HTTP: client}}).GetJSON(ctx, u, map[string]string{"Auth": token})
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
	if !env.Success || env.Code != 200 {
		return core.NewFailure(core.ErrResponse)
	}
	// A successful purchase may return no data. Its caller rechecks ownership.
	if dest != nil && (string(env.Data) == "null" || json.Unmarshal(env.Data, dest) != nil) {
		return core.NewFailure(core.ErrResponse)
	}
	return nil
}

func (c *Client) CheckShare(ctx context.Context, token string) error {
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
	keyword, err := shared.ValidateKeyword(q.Query)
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
			item := ShareCourse{ID: r.ID, Name: shared.CleanField(r.Name), Code: shared.CleanField(r.Code), ReportedCount: r.Count, Deprecated: r.Deprecated, URL: fmt.Sprintf("%s/course/%d", ShareOrigin, r.ID)}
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
	text := shared.FormatRows(out.Items, nil, func(s ShareCourse) string {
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
	ID           int    `json:"id"`
	Name         string `json:"name"`
	Class        int    `json:"class,omitempty"`
	Teacher      string `json:"teacher,omitempty"`
	Type         string `json:"type,omitempty"`
	Extension    string `json:"extension,omitempty"`
	Points       *int   `json:"points,omitempty"`
	Bytes        *int64 `json:"bytes,omitempty"`
	LikeCount    *int   `json:"likeCount,omitempty"`
	DislikeCount *int   `json:"dislikeCount,omitempty"`
	CommentCount *int   `json:"commentCount,omitempty"`
	Purchased    *bool  `json:"purchased,omitempty"`
	Mine         *bool  `json:"mine,omitempty"`
	URL          string `json:"url"`
}

func materialURL(course, class, id int) string {
	if course <= 0 || id <= 0 {
		return ""
	}
	path := fmt.Sprintf("%s/course/%d", ShareOrigin, course)
	if class > 0 {
		path += fmt.Sprintf("/class/%d", class)
	}
	return fmt.Sprintf("%s/material/%d", path, id)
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
	Points       *int            `json:"points"`
	Size         *int64          `json:"size"`
	FileName     string          `json:"file_name"`
	LikeCount    *int            `json:"like_count"`
	DislikeCount *int            `json:"hate_count"`
	CommentCount *int            `json:"comment_count"`
	Purchased    *bool           `json:"has_purchased"`
	Mine         *bool           `json:"is_mine"`
	Block        json.RawMessage `json:"block"`
	Blocked      json.RawMessage `json:"blocked"`
	IsBlocked    json.RawMessage `json:"is_blocked"`
}

// Match the course page's first non-null flag. The live API uses 0 and 1.
func (m *rawShareMaterial) hidden() bool {
	for _, flag := range [...]json.RawMessage{m.Block, m.Blocked, m.IsBlocked} {
		switch string(flag) {
		case "", "null":
			continue
		case "0", "false":
			return false
		default:
			return true
		}
	}
	return false
}

func (c *Client) shareMaterialDetail(ctx context.Context, token string, id int) (*rawShareMaterial, error) {
	var m rawShareMaterial
	if err := c.shareGet(ctx, token, "material/get/"+strconv.Itoa(id), nil, &m); err != nil {
		return nil, err
	}
	m.Name = shared.CleanField(m.Name)
	if m.ID != id || m.Name == "" {
		return nil, core.NewFailure(core.ErrResponse)
	}
	if m.hidden() {
		return nil, &core.Failure{Code: core.ErrDenied, Message: "该资料已受到站点限制，操作已停止。"}
	}
	return &m, nil
}

type shareGroup struct {
	ID      int `json:"id"`
	Teacher struct {
		Name string `json:"name"`
	} `json:"teacher"`
	Materials []rawShareMaterial `json:"materials"`
}

// The course endpoint may return false even after a successful purchase.
// Only report confirmed ownership. One recent history page covers new purchases
// without fetching the details of every item on the course page.
func (c *Client) markRecentSharePurchases(ctx context.Context, token string, items []ShareMaterial) {
	needHistory := false
	for i := range items {
		if items[i].Purchased != nil && !*items[i].Purchased {
			items[i].Purchased = nil
			needHistory = true
		}
	}
	if !needHistory {
		return
	}
	var recent struct {
		Records []struct {
			MaterialID int `json:"material_id"`
			Material   struct {
				ID int `json:"id"`
			} `json:"material"`
		} `json:"records"`
	}
	if err := c.shareGet(ctx, token, "user/materials/purchase", url.Values{"page": {"1"}, "page_size": {"6"}}, &recent); err != nil {
		return
	}
	for i := range items {
		for _, r := range recent.Records {
			if items[i].ID == r.MaterialID || items[i].ID == r.Material.ID {
				items[i].Purchased = new(true)
				break
			}
		}
	}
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
	_, needle, err := shared.PageFilter(q.Query, page)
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
			teacher := shared.CleanField(group.Teacher.Name)
			for _, m := range group.Materials {
				if m.hidden() {
					continue
				}
				// The course page groups older uploads under its current classes.
				// A row can retain different course/class IDs. Use the page and
				// group for links and filters. Unarchived rows have no such group.
				if group.ID == 0 && m.CourseID != 0 && m.CourseID != q.Course {
					return nil, core.NewFailure(core.ErrResponse)
				}
				if m.ID <= 0 || m.CourseID < 0 || m.ClassID < 0 || m.Points != nil && *m.Points < 0 || m.Size != nil && *m.Size < 0 {
					return nil, core.NewFailure(core.ErrResponse)
				}
				item := ShareMaterial{
					ID: m.ID, Name: shared.CleanField(m.Name), Class: group.ID, Teacher: teacher, Type: shared.CleanField(m.Type.Name),
					Extension: m.downloadableExtension(), Points: m.Points, Bytes: m.Size, Purchased: m.Purchased, Mine: m.Mine,
					LikeCount: m.LikeCount, DislikeCount: m.DislikeCount, CommentCount: m.CommentCount,
				}
				if item.Name == "" {
					return nil, core.NewFailure(core.ErrResponse)
				}
				if seen[m.ID] || needle != "" && !strings.Contains(shared.NormalizeSearch(item.Name+" "+teacher+" "+item.Type), needle) {
					continue
				}
				seen[m.ID] = true
				result.Total++
				if result.Total <= (page-1)*size || result.Total > page*size {
					continue
				}
				item.URL = materialURL(q.Course, group.ID, m.ID)
				result.Items = append(result.Items, item)
			}
		}
		if result.Total > page*size {
			result.NextPage = new(page + 1)
		}
		c.markRecentSharePurchases(ctx, token, result.Items)
		return result, nil
	})
	if err != nil {
		return nil, "", err
	}
	text := shared.FormatRows(out.Items, out.NextPage, func(item ShareMaterial) string {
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
		if item.LikeCount != nil && item.DislikeCount != nil {
			price += fmt.Sprintf(" · 点赞 %d · 点踩 %d", *item.LikeCount, *item.DislikeCount)
		}
		if item.CommentCount != nil {
			price += fmt.Sprintf(" · 评论 %d", *item.CommentCount)
		}
		kind := strings.TrimSpace(item.Type + " " + item.Extension)
		return fmt.Sprintf("#%d %s  %s  %s  %s\n%s", item.ID, item.Name, kind, bucket, price, item.URL)
	})
	return out, fmt.Sprintf("传承交大 · 本次匹配 %d 份。兑换会按标价扣分，下载仅限已拥有的资料。\n%s", out.Total, text), nil
}

type ShareFeedbackQuery struct {
	ID        int  `json:"id" jsonschema:"list_sjtu_share_materials 返回的资料编号。"`
	CommentID *int `json:"commentId,omitempty" jsonschema:"读取回复时传入该资料下的主评论编号，留空查主评论。"`
	Page      *int `json:"page,omitempty" jsonschema:"从 1 开始，按时间从早到晚，每页 10 条。"`
}

type ShareComment struct {
	ID           int    `json:"id"`
	ParentID     *int   `json:"parentId,omitempty"`
	CreatedAt    string `json:"createdAt,omitempty"`
	Content      string `json:"content,omitempty"`
	LikeCount    int    `json:"likeCount"`
	DislikeCount int    `json:"dislikeCount"`
	ReplyCount   int    `json:"replyCount"`
	Deleted      bool   `json:"deleted,omitempty"`
	Collapsed    bool   `json:"collapsed,omitempty"`
}

type ShareFeedback struct {
	ID           int            `json:"id"`
	Name         string         `json:"name"`
	LikeCount    int            `json:"likeCount"`
	DislikeCount int            `json:"dislikeCount"`
	CommentCount int            `json:"commentCount" jsonschema:"资料的评论总数，含回复。"`
	CommentID    *int           `json:"commentId,omitempty"`
	Total        int            `json:"total" jsonschema:"当前查询的主评论总数或指定讨论的回复总数。"`
	Page         int            `json:"page"`
	NextPage     *int           `json:"nextPage,omitempty"`
	Items        []ShareComment `json:"items"`
}

// The material counts all comments. Each endpoint paginates its own list.
// The replies embedded in root comments are only previews and may be incomplete.
func (c *Client) GetShareMaterialFeedback(ctx context.Context, q ShareFeedbackQuery) (*ShareFeedback, string, error) {
	const size = 10
	page := 1
	if q.Page != nil {
		page = *q.Page
	}
	if q.ID <= 0 || q.CommentID != nil && *q.CommentID <= 0 || page < 1 || page > 10000 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	out, err := core.WithCredential(ctx, c.Store, core.ServiceShare, core.ValidateToken, func(token, _ string) (*ShareFeedback, error) {
		m, err := c.shareMaterialDetail(ctx, token, q.ID)
		if err != nil {
			return nil, err
		}
		if m.LikeCount == nil || m.DislikeCount == nil || m.CommentCount == nil || *m.LikeCount < 0 || *m.DislikeCount < 0 || *m.CommentCount < 0 {
			return nil, core.NewFailure(core.ErrResponse)
		}
		path := fmt.Sprintf("material/get/%d/comments", q.ID)
		root := 0
		if q.CommentID != nil {
			root = *q.CommentID
			path += fmt.Sprintf("/%d/replies", root)
		}
		var data struct {
			Count   *int `json:"count"`
			Records []struct {
				ID           int    `json:"id"`
				MaterialID   int    `json:"material_id"`
				RootID       int    `json:"root_id"`
				ParentID     *int   `json:"parent_id"`
				CreatedAt    string `json:"created_at"`
				Content      string `json:"content"`
				LikeCount    int    `json:"like_count"`
				DislikeCount int    `json:"hate_count"`
				ReplyCount   int    `json:"reply_count"`
				Deleted      bool   `json:"is_deleted"`
				Collapsed    bool   `json:"is_collapsed"`
			} `json:"records"`
		}
		params := url.Values{"page": {strconv.Itoa(page)}, "page_size": {strconv.Itoa(size)}, "sort": {"old"}}
		if err := c.shareGet(ctx, token, path, params, &data); err != nil {
			return nil, err
		}
		if data.Count == nil || *data.Count < len(data.Records) || len(data.Records) > size {
			return nil, core.NewFailure(core.ErrResponse)
		}
		result := &ShareFeedback{
			ID: m.ID, Name: m.Name, LikeCount: *m.LikeCount, DislikeCount: *m.DislikeCount, CommentCount: *m.CommentCount,
			CommentID: q.CommentID, Total: *data.Count, Page: page, Items: []ShareComment{},
		}
		for _, r := range data.Records {
			if r.ID <= 0 || r.MaterialID != m.ID || r.RootID != root || r.LikeCount < 0 || r.DislikeCount < 0 || r.ReplyCount < 0 {
				return nil, core.NewFailure(core.ErrResponse)
			}
			item := ShareComment{
				ID: r.ID, ParentID: r.ParentID, CreatedAt: shared.CleanField(r.CreatedAt), ReplyCount: r.ReplyCount,
				LikeCount: r.LikeCount, DislikeCount: r.DislikeCount, Deleted: r.Deleted, Collapsed: r.Collapsed,
			}
			if !item.Deleted && !item.Collapsed {
				item.Content = shared.CleanText(r.Content, 1000)
			}
			result.Items = append(result.Items, item)
		}
		if result.Total > page*size {
			result.NextPage = new(page + 1)
		}
		return result, nil
	})
	if err != nil {
		return nil, "", err
	}
	label := "主评论"
	if out.CommentID != nil {
		label = fmt.Sprintf("评论 #%d 下的回复", *out.CommentID)
	}
	text := shared.FormatRows(out.Items, out.NextPage, func(item ShareComment) string {
		header := fmt.Sprintf("#%d  %s", item.ID, item.CreatedAt)
		if item.ParentID != nil {
			header += fmt.Sprintf(" · 回复 #%d", *item.ParentID)
		}
		if item.ReplyCount > 0 {
			header += fmt.Sprintf(" · %d 条回复", item.ReplyCount)
		}
		if item.Deleted {
			return header + " · 已删除"
		}
		if item.Collapsed {
			return header + " · 已折叠"
		}
		return fmt.Sprintf("%s · 点赞 %d · 点踩 %d\n%s", header, item.LikeCount, item.DislikeCount, item.Content)
	})
	return out, fmt.Sprintf("传承交大 · 资料 #%d《%s》\n点赞 %d · 点踩 %d · 评论 %d（含回复）\n%s共 %d 条 · 第 %d 页\n%s",
		out.ID, out.Name, out.LikeCount, out.DislikeCount, out.CommentCount, label, out.Total, out.Page, text), nil
}
