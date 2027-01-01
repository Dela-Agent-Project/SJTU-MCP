package services

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

const WJOrigin = "https://wj.sjtu.edu.cn"
const WJListURL = WJOrigin + "/questionnaire/list"
const wjCreated = "/questionnaire/created"

type WJListQuery struct {
	Query string `json:"query,omitempty" jsonschema:"仅在本机按问卷名称筛选。"`
	Page  int    `json:"page,omitempty" jsonschema:"本地页码，从 1 开始，每页 20 份。"`
}
type WJQuery struct {
	ID int `json:"id" jsonschema:"从 list_sjtu_questionnaires 获取的本人问卷编号。"`
}
type WJSummary struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Status      string `json:"status"`
	Submissions *int   `json:"submissions,omitempty"`
}
type WJPage struct {
	Items    []WJSummary `json:"items"`
	Total    int         `json:"total"`
	NextPage int         `json:"nextPage,omitempty"`
}
type WJDetail struct {
	Form       WJSummary `json:"form"`
	EditorURL  string    `json:"editorUrl"`
	PreviewURL string    `json:"previewUrl,omitempty"`
}
type wjRecord struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	Status *int   `json:"status"`
	Count  *int   `json:"submit_count"`
	Alias  string `json:"alias"`
}

// Only ever send the WJ session to the fixed questionnaire origin. Do not
// follow redirects or propagate server messages, which can contain user data.
func (c *Client) wjGet(ctx context.Context, token, suffix string, dest any) error {
	target, err := url.Parse(WJOrigin + "/api/v1/manage" + suffix)
	if err != nil {
		return core.NewFailure(core.ErrUsage)
	}
	client := core.NewManualHTTPClient()
	client.Transport = c.httpClient().Transport
	body, _, err := (&Client{HTTP: client}).GetJSON(ctx, target, map[string]string{"auth": token})
	if err != nil {
		return err
	}
	var env struct {
		Success *bool           `json:"success"`
		Data    json.RawMessage `json:"data"`
	}
	if json.Unmarshal(body, &env) != nil || env.Success == nil || !*env.Success ||
		bytes.Equal(env.Data, []byte("null")) || json.Unmarshal(env.Data, dest) != nil {
		return core.NewFailure(core.ErrResponse)
	}
	return nil
}

// Status checks do not need to fetch the user's questionnaires.
func (c *Client) checkWJ(ctx context.Context, token string) error {
	var profile struct {
		Role *int `json:"role"`
	}
	if err := c.wjGet(ctx, token, "/user/profile", &profile); err != nil {
		return err
	}
	if profile.Role == nil {
		return core.NewFailure(core.ErrResponse)
	}
	if *profile.Role == 2 {
		return core.NewFailure(core.ErrDenied)
	}
	return nil
}

func (r wjRecord) summary() (WJSummary, error) {
	if r.ID <= 0 || r.Status == nil || (r.Count != nil && *r.Count < 0) {
		return WJSummary{}, core.NewFailure(core.ErrResponse)
	}
	label := map[int]string{0: "未发布", 1: "已发布", 2: "已结束", 4: "被管理员暂停"}[*r.Status]
	if label == "" {
		label = "状态未知"
	}
	return WJSummary{ID: r.ID, Name: CleanField(r.Name), Status: label, Submissions: r.Count}, nil
}

func (c *Client) wjOwned(ctx context.Context, token string) ([]WJSummary, error) {
	var data json.RawMessage
	if err := c.wjGet(ctx, token, wjCreated+"?archive=0", &data); err != nil {
		return nil, err
	}
	var rows []wjRecord
	if json.Unmarshal(data, &rows) != nil {
		var group struct {
			Unarchived []wjRecord `json:"unarchived"`
			Archived   []wjRecord `json:"archived_group"`
		}
		if json.Unmarshal(data, &group) != nil || group.Unarchived == nil {
			return nil, core.NewFailure(core.ErrResponse)
		}
		rows = append(group.Archived, group.Unarchived...)
	}
	forms := make([]WJSummary, 0, len(rows))
	for _, r := range rows {
		s, err := r.summary()
		if err != nil {
			return nil, err
		}
		forms = append(forms, s)
	}
	return forms, nil
}

func wjLabel(s WJSummary) string {
	count := "回收数未知"
	if s.Submissions != nil {
		count = fmt.Sprintf("已回收 %d 份", *s.Submissions)
	}
	return fmt.Sprintf("#%d %s · %s · %s", s.ID, s.Name, s.Status, count)
}

func (c *Client) ListWJ(ctx context.Context, q WJListQuery) (*WJPage, string, error) {
	page, err := ValidatePage(q.Page)
	if err != nil || len(q.Query) > 500 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	forms, err := core.WithCredential(ctx, c.Store, core.ServiceWJ, core.ValidateToken, func(token, _ string) ([]WJSummary, error) { return c.wjOwned(ctx, token) })
	if err != nil {
		return nil, "", err
	}
	out := &WJPage{Items: []WJSummary{}}
	term := NormalizeSearch(strings.TrimSpace(q.Query))
	for _, s := range forms {
		if !strings.Contains(NormalizeSearch(s.Name), term) {
			continue
		}
		out.Total++
		if out.Total > (page-1)*20 && out.Total <= page*20 {
			out.Items = append(out.Items, s)
		}
	}
	if out.Total > page*20 {
		out.NextPage = page + 1
	}
	var lines []string
	for _, s := range out.Items {
		lines = append(lines, wjLabel(s))
	}
	if len(lines) == 0 {
		lines = append(lines, "本页没有匹配的问卷。")
	}
	if out.NextPage != 0 {
		lines = append(lines, fmt.Sprintf("下一页 %d", out.NextPage))
	}
	return out, strings.Join(lines, "\n"), nil
}

var wjAlias = regexp.MustCompile(`^[A-Za-z0-9_-]{1,100}$`)

// Check membership in "created by me" in the same login snapshot. Do not
// access shared questionnaires, response rows, export links or permission lists.
func (c *Client) GetWJ(ctx context.Context, q WJQuery) (*WJDetail, string, error) {
	if q.ID <= 0 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	out, err := core.WithCredential(ctx, c.Store, core.ServiceWJ, core.ValidateToken, func(token, _ string) (*WJDetail, error) {
		forms, err := c.wjOwned(ctx, token)
		if err != nil {
			return nil, err
		}
		for _, s := range forms {
			if s.ID != q.ID {
				continue
			}
			id := strconv.Itoa(q.ID)
			var detail wjRecord
			if err := c.wjGet(ctx, token, wjCreated+"/"+id+"/get", &detail); err != nil {
				return nil, err
			}
			if detail.ID != s.ID {
				return nil, core.NewFailure(core.ErrResponse)
			}
			if detail.Count == nil {
				detail.Count = s.Submissions
			}
			summary, err := detail.summary()
			if err != nil {
				return nil, err
			}
			d := &WJDetail{Form: summary, EditorURL: WJOrigin + "/questionnaire/edit/" + id}
			if wjAlias.MatchString(detail.Alias) {
				d.PreviewURL = WJOrigin + "/q/" + detail.Alias + "?preview=true"
			}
			return d, nil
		}
		return nil, core.NewFailure(core.ErrNotFound)
	})
	if err != nil {
		return nil, "", err
	}
	msg := wjLabel(out.Form) + "\n编辑页 " + out.EditorURL
	if out.PreviewURL != "" {
		msg += "\n预览 " + out.PreviewURL
	}
	return out, msg, nil
}
