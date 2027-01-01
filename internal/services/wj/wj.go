package wj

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
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

const Origin = "https://wj.sjtu.edu.cn"
const ListURL = Origin + "/questionnaire/list"
const created = "/questionnaire/created"

type ListQuery struct {
	Query string `json:"query,omitempty" jsonschema:"仅在本机按问卷名称筛选。"`
	Page  int    `json:"page,omitempty" jsonschema:"本地页码，从 1 开始，每页 20 份。"`
}

type Query struct {
	ID int `json:"id" jsonschema:"从 list_sjtu_questionnaires 获取的本人问卷编号。"`
}

type Summary struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Status      string `json:"status"`
	Submissions *int   `json:"submissions,omitempty"`
}

type Page struct {
	Items    []Summary `json:"items"`
	Total    int       `json:"total"`
	NextPage *int      `json:"nextPage,omitempty"`
}

type Detail struct {
	Form       Summary `json:"form"`
	EditorURL  string  `json:"editorUrl"`
	PreviewURL string  `json:"previewUrl,omitempty"`
}

type record struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	Status *int   `json:"status"`
	Count  *int   `json:"submit_count"`
	Alias  string `json:"alias"`
}

// Only ever send the WJ session to the fixed questionnaire origin. Do not
// follow redirects or propagate server messages, which can contain user data.
func (c *Client) get(ctx context.Context, token, suffix string, dest any) error {
	target, err := url.Parse(Origin + "/api/v1/manage" + suffix)
	if err != nil {
		return core.NewFailure(core.ErrUsage)
	}
	client := core.NewManualHTTPClient()
	client.Transport = c.HTTPClient().Transport
	body, _, err := (&account.Session{HTTP: client}).GetJSON(ctx, target, map[string]string{"auth": token})
	if err != nil {
		return err
	}
	var env struct {
		Success bool            `json:"success"`
		Data    json.RawMessage `json:"data"`
	}
	if json.Unmarshal(body, &env) != nil || !env.Success ||
		bytes.Equal(env.Data, []byte("null")) || json.Unmarshal(env.Data, dest) != nil {
		return core.NewFailure(core.ErrResponse)
	}
	return nil
}

// Status checks do not need to fetch the user's questionnaires.
func (c *Client) Check(ctx context.Context, token string) error {
	var profile struct {
		Role *int `json:"role"`
	}
	if err := c.get(ctx, token, "/user/profile", &profile); err != nil {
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

func (r record) summary() (Summary, error) {
	if r.ID <= 0 || r.Status == nil || (r.Count != nil && *r.Count < 0) {
		return Summary{}, core.NewFailure(core.ErrResponse)
	}
	label := map[int]string{0: "未发布", 1: "已发布", 2: "已结束", 4: "被管理员暂停"}[*r.Status]
	if label == "" {
		label = "状态未知"
	}
	return Summary{ID: r.ID, Name: shared.CleanField(r.Name), Status: label, Submissions: r.Count}, nil
}

func (c *Client) owned(ctx context.Context, token string) ([]Summary, error) {
	var data json.RawMessage
	if err := c.get(ctx, token, created+"?archive=0", &data); err != nil {
		return nil, err
	}
	var rows []record
	if json.Unmarshal(data, &rows) != nil {
		var group struct {
			Unarchived []record `json:"unarchived"`
			Archived   []record `json:"archived_group"`
		}
		if json.Unmarshal(data, &group) != nil || group.Unarchived == nil {
			return nil, core.NewFailure(core.ErrResponse)
		}
		rows = append(group.Archived, group.Unarchived...)
	}
	forms := make([]Summary, 0, len(rows))
	for _, r := range rows {
		s, err := r.summary()
		if err != nil {
			return nil, err
		}
		forms = append(forms, s)
	}
	return forms, nil
}

func label(s Summary) string {
	count := "回收数未知"
	if s.Submissions != nil {
		count = fmt.Sprintf("已回收 %d 份", *s.Submissions)
	}
	return fmt.Sprintf("#%d %s · %s · %s", s.ID, s.Name, s.Status, count)
}

func (c *Client) List(ctx context.Context, q ListQuery) (*Page, string, error) {
	page, term, err := shared.PageFilter(q.Query, q.Page)
	if err != nil {
		return nil, "", err
	}
	forms, err := core.WithCredential(ctx, c.Store, core.ServiceWJ, core.ValidateToken, func(token, _ string) ([]Summary, error) { return c.owned(ctx, token) })
	if err != nil {
		return nil, "", err
	}
	const pageSize = 20
	out := &Page{Items: []Summary{}}
	for _, f := range forms {
		if strings.Contains(shared.NormalizeSearch(f.Name), term) {
			out.Total++
			if (out.Total-1)/pageSize == page-1 {
				out.Items = append(out.Items, f)
			}
		}
	}
	if out.Total > pageSize*page {
		out.NextPage = new(page + 1)
	}
	return out, shared.FormatRows(out.Items, out.NextPage, label), nil
}

// Check membership within this login before any detail, result or write request.
func (c *Client) find(ctx context.Context, token string, id int) (Summary, error) {
	forms, err := c.owned(ctx, token)
	if err != nil {
		return Summary{}, err
	}
	for _, f := range forms {
		if f.ID == id {
			return f, nil
		}
	}
	return Summary{}, core.NewFailure(core.ErrNotFound)
}

var validAlias = regexp.MustCompile(`^[A-Za-z0-9_-]{1,100}$`)

func (c *Client) Get(ctx context.Context, q Query) (*Detail, string, error) {
	if q.ID <= 0 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	out, err := core.WithCredential(ctx, c.Store, core.ServiceWJ, core.ValidateToken, func(token, _ string) (*Detail, error) {
		item, err := c.find(ctx, token, q.ID)
		if err != nil {
			return nil, err
		}
		id := strconv.Itoa(q.ID)
		var rec record
		if err := c.get(ctx, token, created+"/"+id+"/get", &rec); err != nil {
			return nil, err
		}
		if rec.ID != q.ID {
			return nil, core.NewFailure(core.ErrResponse)
		}
		if rec.Count == nil {
			rec.Count = item.Submissions
		}
		summary, err := rec.summary()
		if err != nil {
			return nil, err
		}
		detail := &Detail{Form: summary, EditorURL: Origin + "/questionnaire/edit/" + id}
		if validAlias.MatchString(rec.Alias) {
			detail.PreviewURL = Origin + "/q/" + rec.Alias + "?preview=true"
		}
		return detail, nil
	})
	if err != nil {
		return nil, "", err
	}
	msg := label(out.Form) + "\n编辑页 " + out.EditorURL
	if out.PreviewURL != "" {
		msg += "\n预览 " + out.PreviewURL
	}
	return out, msg, nil
}
