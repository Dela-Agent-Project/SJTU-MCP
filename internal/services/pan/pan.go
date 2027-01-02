package pan

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

const (
	Origin   = "https://pan.sjtu.edu.cn"
	LoginURL = Origin + "/user/v1/sign-in/sso-login-redirect/xpw8ou8y?auto_redirect=true&from=web&custom_state=4ycSqbzfqM9mPuzOKmvTUQ%25253D%25253D"
)

type space struct {
	Library string `json:"libraryId"`
	Space   string `json:"spaceId"`
	Token   string `json:"accessToken"`
}

// Connect exchanges a one-time jAccount SSO callback code for a pan user token,
// verifies it against the personal space API, and persists it in the store.
func (c *Client) Connect(ctx context.Context, code string) error {
	if strings.TrimSpace(code) == "" {
		return core.NewFailure(core.ErrInvalidCredential)
	}
	q := url.Values{
		"device_id":  {"Chrome 131.0.0.0"},
		"type":       {"sso"},
		"credential": {code},
	}
	var user struct {
		Token string `json:"userToken"`
	}
	err := c.Request(ctx, http.MethodPost, Origin+"/user/v1/sign-in/verify-account-login/xpw8ou8y?"+q.Encode(), nil, nil, &user)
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
	err := c.Request(ctx, http.MethodPost, Origin+"/user/v1/space/1/personal?user_token="+url.QueryEscape(token), nil, nil, &s)
	if err != nil {
		return s, err
	}
	if s.Library == "" || s.Space == "" || s.Token == "" {
		return s, core.NewFailure(core.ErrExpired)
	}
	return s, nil
}

// Check verifies that token can resolve the user's personal pan space.
func (c *Client) Check(ctx context.Context, token string) error {
	_, err := c.personal(ctx, token)
	return err
}

func withSpace[T any](ctx context.Context, c *Client, fn func(space) (*T, error)) (*T, error) {
	return core.WithCredential(ctx, c.Store, core.ServicePan, core.ValidateToken, func(token, _ string) (*T, error) {
		s, err := c.personal(ctx, token)
		if err != nil {
			return nil, err
		}
		return fn(s)
	})
}

func cleanPath(raw string) (string, error) {
	for _, r := range raw {
		if unicode.IsControl(r) {
			return "", core.NewFailure(core.ErrUsage)
		}
	}
	p := strings.Trim(raw, "/")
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
	u := Origin + "/api/v1/" + kind + "/" + url.PathEscape(s.Library) + "/" + url.PathEscape(s.Space)
	if path != "" {
		for part := range strings.SplitSeq(path, "/") {
			u += "/" + url.PathEscape(part)
		}
	}
	return u + "?" + q.Encode()
}

// PanPathQuery identifies a file or directory path inside SJTU Pan.
type PanPathQuery struct {
	Path string `json:"path" jsonschema:"云盘绝对路径，根目录为 /。"`
}

// PanEntry represents sanitized metadata for one pan file or directory.
type PanEntry struct {
	Name          string      `json:"name"`
	Type          string      `json:"type"`
	Size          json.Number `json:"size,omitempty"`
	Modified      string      `json:"modificationTime,omitempty"`
	Created       string      `json:"creationTime,omitempty"`
	LocalModified string      `json:"localModificationTime,omitempty"`
}

// PanListing holds the contents of one pan directory.
type PanListing struct {
	Path  string     `json:"path"`
	Items []PanEntry `json:"items"`
}

// PanActionResult reports the outcome of a non-transfer pan mutation.
type PanActionResult struct {
	Action string `json:"action"`
	Path   string `json:"path"`
}

func sanitizeEntry(e PanEntry) PanEntry {
	e.Name = shared.CleanField(e.Name)
	e.Modified = shared.LocalTime(e.Modified)
	e.Created = shared.LocalTime(e.Created)
	e.LocalModified = shared.LocalTime(e.LocalModified)
	return e
}

func formatBytes(n int64) string {
	if n < 0 {
		return ""
	}
	units := []string{"B", "KiB", "MiB", "GiB", "TiB"}
	if n < 1024 {
		return strconv.FormatInt(n, 10) + " B"
	}
	val := float64(n)
	i := 0
	for val >= 1024 && i < len(units)-1 {
		val /= 1024
		i++
	}
	return fmt.Sprintf("%.1f %s", val, units[i])
}

func formatSize(num json.Number) string {
	if num == "" {
		return ""
	}
	n, err := num.Int64()
	if err != nil {
		return string(num)
	}
	return formatBytes(n)
}

func displayPath(cleaned string) string {
	if cleaned == "" {
		return "/"
	}
	return "/" + cleaned
}

func formatListing(out *PanListing) string {
	var lines []string
	lines = append(lines, fmt.Sprintf("云盘目录 %s（共 %d 项）", out.Path, len(out.Items)))
	if len(out.Items) == 0 {
		lines = append(lines, "目录为空。")
		return strings.Join(lines, "\n")
	}
	for _, it := range out.Items {
		kind := "[文件]"
		if it.Type == "dir" {
			kind = "[目录]"
		}
		parts := []string{kind + " " + it.Name}
		if it.Type != "dir" {
			if sz := formatSize(it.Size); sz != "" {
				parts = append(parts, sz)
			}
		}
		if it.Modified != "" {
			parts = append(parts, it.Modified)
		}
		lines = append(lines, strings.Join(parts, "  "))
	}
	return strings.Join(lines, "\n")
}

func formatEntry(path string, e *PanEntry) string {
	kind := "文件"
	if e.Type == "dir" {
		kind = "目录"
	}
	var lines []string
	lines = append(lines, fmt.Sprintf("交大云盘 %s  %s", kind, path))
	if e.Name != "" {
		lines = append(lines, "名称  "+e.Name)
	}
	if e.Type == "file" {
		if sz := formatSize(e.Size); sz != "" {
			lines = append(lines, fmt.Sprintf("大小  %s（%s 字节）", sz, e.Size.String()))
		}
	}
	if e.Created != "" {
		lines = append(lines, "创建时间  "+e.Created)
	}
	if e.Modified != "" {
		lines = append(lines, "修改时间  "+e.Modified)
	}
	if e.LocalModified != "" {
		lines = append(lines, "本地修改时间  "+e.LocalModified)
	}
	return strings.Join(lines, "\n")
}

// List enumerates all entries inside the given pan directory (up to 50 pages of 200 items).
func (c *Client) List(ctx context.Context, q PanPathQuery) (*PanListing, string, error) {
	p, err := cleanPath(q.Path)
	if err != nil {
		return nil, "", err
	}
	out, err := withSpace(ctx, c, func(s space) (*PanListing, error) {
		listing := &PanListing{Path: displayPath(p), Items: []PanEntry{}}
		for page := 1; page <= 50; page++ {
			var data struct {
				Contents []PanEntry  `json:"contents"`
				Total    json.Number `json:"totalNum"`
			}
			args := url.Values{
				"page":          {strconv.Itoa(page)},
				"page_size":     {"200"},
				"order_by":      {"name"},
				"order_by_type": {"asc"},
			}
			if err := c.Request(ctx, http.MethodGet, s.endpoint("directory", p, args), nil, nil, &data); err != nil {
				return nil, err
			}
			if data.Contents == nil {
				return nil, core.NewFailure(core.ErrResponse)
			}
			for _, item := range data.Contents {
				listing.Items = append(listing.Items, sanitizeEntry(item))
			}
			total, totalErr := data.Total.Int64()
			if len(data.Contents) < 200 || (totalErr == nil && int64(len(listing.Items)) >= total) {
				return listing, nil
			}
		}
		return nil, core.NewFailure(core.ErrPagination)
	})
	if err != nil {
		return nil, "", err
	}
	return out, formatListing(out), nil
}

// Info retrieves metadata for a file or directory in SJTU Pan.
func (c *Client) Info(ctx context.Context, q PanPathQuery) (*PanEntry, string, error) {
	p, err := cleanPath(q.Path)
	if err != nil {
		return nil, "", err
	}
	out, err := withSpace(ctx, c, func(s space) (*PanEntry, error) {
		var entry PanEntry
		if err := c.Request(ctx, http.MethodGet, s.endpoint("directory", p, url.Values{"info": {""}}), nil, nil, &entry); err != nil {
			return nil, err
		}
		if entry.Type != "file" && entry.Type != "dir" {
			return nil, core.NewFailure(core.ErrResponse)
		}
		clean := sanitizeEntry(entry)
		return &clean, nil
	})
	if err != nil {
		return nil, "", err
	}
	return out, formatEntry(displayPath(p), out), nil
}

func (c *Client) change(ctx context.Context, method, target string, data any) ([]byte, error) {
	raw := []byte{}
	if data != nil {
		var err error
		raw, err = json.Marshal(data)
		if err != nil {
			return nil, core.NewFailure(core.ErrUsage)
		}
	}
	resp, err := c.Send(ctx, method, target, map[string]string{"Content-Type": "application/json"}, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if err = account.CheckStatus(resp.StatusCode); err != nil {
		return nil, err
	}
	raw, err = core.ReadBodyLimit(resp.Body, 4<<20, core.ErrResponse)
	var check struct {
		Status json.Number `json:"status"`
	}
	if err != nil || (len(raw) > 0 && json.Unmarshal(raw, &check) != nil) || (check.Status != "" && check.Status != "0") {
		return nil, account.Uncertain()
	}
	return raw, nil
}

// Mkdir creates a new directory at q.Path using conflict_resolution_strategy=ask.
func (c *Client) Mkdir(ctx context.Context, q PanPathQuery) (*PanActionResult, string, error) {
	p, err := cleanPath(q.Path)
	if err != nil || p == "" {
		return nil, "", &core.Failure{Code: core.ErrUsage, Message: "请指定要创建的非空云盘目录路径。"}
	}
	out, err := withSpace(ctx, c, func(s space) (*PanActionResult, error) {
		target := s.endpoint("directory", p, url.Values{"conflict_resolution_strategy": {"ask"}})
		if _, err := c.change(ctx, http.MethodPut, target, nil); err != nil {
			return nil, err
		}
		return &PanActionResult{Action: "mkdir", Path: displayPath(p)}, nil
	})
	if err != nil {
		return nil, "", err
	}
	return out, fmt.Sprintf("已在交大云盘创建目录 %s。", out.Path), nil
}
