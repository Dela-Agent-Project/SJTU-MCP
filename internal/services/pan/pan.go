package pan

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
)

const origin = "https://pan.sjtu.edu.cn"
const LoginURL = origin + "/user/v1/sign-in/sso-login-redirect/xpw8ou8y?auto_redirect=true&from=web&custom_state=4ycSqbzfqM9mPuzOKmvTUQ%25253D%25253D"

type Client struct{ account.Session }
type space struct {
	Library string `json:"libraryId"`
	Space   string `json:"spaceId"`
	Token   string `json:"accessToken"`
}

func (c *Client) Connect(ctx context.Context, code string) error {
	q := url.Values{"device_id": {"Chrome 131.0.0.0"}, "type": {"sso"}, "credential": {code}}
	var user struct {
		Token string `json:"userToken"`
	}
	err := c.Request(ctx, "POST", origin+"/user/v1/sign-in/verify-account-login/xpw8ou8y?"+q.Encode(), nil, nil, &user)
	if err != nil {
		return err
	}
	if user.Token == "" {
		return core.NewFailure(core.ErrResponse)
	}
	if err = c.Check(ctx, user.Token); err != nil {
		return err
	}
	return c.Store.SaveToken(ctx, core.ServicePan, user.Token)
}

func (c *Client) personal(ctx context.Context, token string) (space, error) {
	var s space
	err := c.Request(ctx, "POST", origin+"/user/v1/space/1/personal?user_token="+url.QueryEscape(token), nil, nil, &s)
	if err != nil {
		return s, err
	}
	if s.Library == "" || s.Space == "" || s.Token == "" {
		return s, core.NewFailure(core.ErrExpired)
	}
	return s, nil
}

func (c *Client) Check(ctx context.Context, token string) error {
	_, err := c.personal(ctx, token)
	return err
}

func use[T any](ctx context.Context, c *Client, fn func(space, string) (*T, error)) (*T, string, error) {
	return account.Result(core.WithCredential(ctx, c.Store, core.ServicePan, core.ValidateToken, func(token, id string) (*T, error) {
		s, e := c.personal(ctx, token)
		if e != nil {
			return nil, e
		}
		return fn(s, id)
	}))
}

func clean(path string) (string, error) {
	p := strings.Trim(path, "/")
	if p == "" {
		return "", nil
	}
	for part := range strings.SplitSeq(p, "/") {
		if part == "." || part == ".." || part == "" || strings.ContainsAny(part, "\\\r\n\x00") {
			return "", core.NewFailure(core.ErrUsage)
		}
	}
	return p, nil
}

func (s space) endpoint(kind, path string, q url.Values) string {
	if q == nil {
		q = url.Values{}
	}
	q.Set("access_token", s.Token)
	u := origin + "/api/v1/" + kind + "/" + url.PathEscape(s.Library) + "/" + url.PathEscape(s.Space)
	if path != "" {
		for part := range strings.SplitSeq(path, "/") {
			u += "/" + url.PathEscape(part)
		}
	}
	return u + "?" + q.Encode()
}

type Query struct {
	Path string `json:"path" jsonschema:"云盘绝对路径，根目录为 /。"`
}

type Entry struct {
	Name          string      `json:"name"`
	Type          string      `json:"type"`
	Size          json.Number `json:"size,omitempty"`
	Modified      string      `json:"modificationTime,omitempty"`
	Created       string      `json:"creationTime,omitempty"`
	LocalModified string      `json:"localModificationTime,omitempty"`
}

type Listing struct {
	Items []Entry `json:"items"`
}

func (c *Client) List(ctx context.Context, q Query) (*Listing, string, error) {
	p, e := clean(q.Path)
	if e != nil {
		return nil, "", e
	}
	return use(ctx, c, func(s space, _ string) (*Listing, error) {
		out := &Listing{Items: []Entry{}}
		for page := 1; page <= 50; page++ {
			var data struct {
				Contents []Entry
				Total    json.Number `json:"totalNum"`
			}
			args := url.Values{"page": {strconv.Itoa(page)}, "page_size": {"200"}, "order_by": {"name"}, "order_by_type": {"asc"}}
			if e := c.Request(ctx, "GET", s.endpoint("directory", p, args), nil, nil, &data); e != nil {
				return nil, e
			}
			if data.Contents == nil {
				return nil, core.NewFailure(core.ErrResponse)
			}
			out.Items = append(out.Items, data.Contents...)
			total, e := data.Total.Int64()
			if len(data.Contents) < 200 || e == nil && int64(len(out.Items)) >= total {
				return out, nil
			}
		}
		return nil, core.NewFailure(core.ErrPagination)
	})
}

func (c *Client) Info(ctx context.Context, q Query) (*Entry, string, error) {
	p, e := clean(q.Path)
	if e != nil {
		return nil, "", e
	}
	return use(ctx, c, func(s space, _ string) (*Entry, error) {
		var out Entry
		if e := c.Request(ctx, "GET", s.endpoint("directory", p, url.Values{"info": {""}}), nil, nil, &out); e != nil {
			return nil, e
		}
		if out.Type != "file" && out.Type != "dir" {
			return nil, core.NewFailure(core.ErrResponse)
		}
		return &out, nil
	})
}

func (c *Client) change(ctx context.Context, method, target string, data any) ([]byte, error) {
	raw := []byte{}
	if data != nil {
		raw, _ = json.Marshal(data)
	}
	resp, e := c.Send(ctx, method, target, map[string]string{"Content-Type": "application/json"}, bytes.NewReader(raw))
	if e != nil {
		return nil, e
	}
	defer resp.Body.Close()
	if e = account.CheckStatus(resp.StatusCode); e != nil {
		return nil, e
	}
	raw, e = core.ReadBodyLimit(resp.Body, 4<<20, core.ErrResponse)
	var check struct{ Status json.Number }
	if e != nil || len(raw) > 0 && json.Unmarshal(raw, &check) != nil || check.Status != "" && check.Status != "0" {
		return nil, account.Uncertain()
	}
	return raw, nil
}

func (c *Client) Mkdir(ctx context.Context, q Query) (*account.Receipt, string, error) {
	p, e := clean(q.Path)
	if e != nil || p == "" {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	return use(ctx, c, func(s space, id string) (*account.Receipt, error) {
		if e := c.Store.Approve(ctx, core.ServicePan, id, fmt.Sprintf("交大云盘 · 在空间 %s 新建目录", s.Space), q); e != nil {
			return nil, e
		}
		_, e := c.change(ctx, "PUT", s.endpoint("directory", p, url.Values{"conflict_resolution_strategy": {"ask"}}), nil)
		return &account.Receipt{Action: "mkdir"}, e
	})
}
