package wj

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gofrs/flock"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

// Serialize the read-check-write sequence across CLI and MCP processes.
func (c *Client) lockWrites() (func(), error) {
	home, err := c.Store.DataHome()
	if err != nil {
		return nil, err
	}
	lock := flock.New(filepath.Join(home, ".wj-write.lock"))
	if ok, err := lock.TryLock(); err != nil || !ok {
		return nil, shared.Failure(core.ErrBusy, "已有问卷正在写入或无法取得写入锁，本次未提交。")
	}
	return func() { _ = lock.Unlock() }, nil
}

// Reads can take long enough for another window to switch accounts. Check
// the original login again before each write, not just after the operation.
func (c *Client) write(ctx context.Context, login, method, path string, in, out any) error {
	_, err := core.WithCredential(ctx, c.Store, core.ServiceWJ, core.ValidateToken, func(token, current string) (struct{}, error) {
		if current != login {
			return struct{}{}, core.NewFailure(core.ErrChanged)
		}
		return struct{}{}, c.send(ctx, token, method, path, in, out)
	})
	return err
}

// Use a redirect-free client. Never retry an
// ambiguous write. The caller must read back server state before continuing.
func (c *Client) send(ctx context.Context, token, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return core.NewFailure(core.ErrUsage)
		}
		body = bytes.NewReader(b)
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, Origin+"/api/v1/manage"+created+path, body)
	if err != nil {
		return core.NewFailure(core.ErrUsage)
	}
	req.Header.Set("auth", token)
	req.Header.Set("Accept", "application/json")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := core.NewManualHTTPClient()
	client.Transport = c.HTTPClient().Transport
	resp, err := client.Do(req)
	if err != nil {
		return core.NewFailure(core.ErrNetwork)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case 401:
		return core.NewFailure(core.ErrExpired)
	case 403:
		return core.NewFailure(core.ErrDenied)
	case 429:
		return core.NewFailure(core.ErrRateLimit)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &core.Failure{Code: core.ErrResponse, Message: fmt.Sprintf("问卷写入返回 HTTP %d，请先核对官网状态，勿重复提交。", resp.StatusCode)}
	}
	data, err := core.ReadBodyLimit(resp.Body, 8<<20, core.ErrResponse)
	if err != nil {
		return err
	}
	var env struct {
		Success bool            `json:"success"`
		Data    json.RawMessage `json:"data"`
	}
	if json.Unmarshal(data, &env) != nil || !env.Success {
		return core.NewFailure(core.ErrResponse)
	}
	if out != nil && json.Unmarshal(env.Data, out) != nil {
		return core.NewFailure(core.ErrResponse)
	}
	return nil
}

func (c *Client) createBlank(ctx context.Context, login string) (int, error) {
	var fresh struct {
		ID int `json:"id"`
	}
	if err := c.write(ctx, login, "POST", "?archive=0", nil, &fresh); err != nil {
		return 0, err
	}
	if fresh.ID <= 0 {
		return 0, core.NewFailure(core.ErrResponse)
	}
	return fresh.ID, nil
}

type snapshot struct {
	Detail    map[string]json.RawMessage
	Questions []json.RawMessage
	Form      record
}

func (c *Client) readDraft(ctx context.Context, token string, id int) (*snapshot, error) {
	if id <= 0 {
		return nil, core.NewFailure(core.ErrUsage)
	}
	form, err := c.find(ctx, token, id)
	if err != nil {
		return nil, err
	}
	if form.Status != "未发布" || form.Submissions == nil || *form.Submissions != 0 {
		return nil, invalid("只支持本人未发布且确认无答卷的草稿。")
	}
	path := created + "/" + strconv.Itoa(id)
	snap := &snapshot{}
	var raw json.RawMessage
	if err = c.get(ctx, token, path+"/get", &raw); err != nil {
		return nil, err
	}
	if json.Unmarshal(raw, &snap.Detail) != nil || json.Unmarshal(raw, &snap.Form) != nil || snap.Form.ID != id || snap.Form.Status == nil || *snap.Form.Status != 0 || snap.Form.Count != nil && *snap.Form.Count != 0 {
		return nil, core.NewFailure(core.ErrResponse)
	}
	if err = c.get(ctx, token, path+"/questions", &snap.Questions); err != nil {
		return nil, err
	}
	return snap, nil
}

func (s *snapshot) version(login string) string {
	// Ignore server timestamps that do not affect the content the user reviews.
	parts := []any{login, s.Form.ID, s.Form.Name, s.Form.Alias, s.Questions}
	for _, k := range []string{"setting", "permission", "description", "attachment_ids"} {
		parts = append(parts, s.Detail[k])
	}
	b, _ := json.Marshal(parts)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

type wireItem struct {
	Value string `json:"value"`
	Title string `json:"title"`
	Count int    `json:"count"`
}

type wireCondition struct {
	ID    int    `json:"question_id"`
	Type  string `json:"type"`
	Value string `json:"value"`
}

type wireQuestion struct {
	ID          int               `json:"id"`
	New         bool              `json:"new,omitempty"`
	Kind        int               `json:"type"`
	Title       string            `json:"title"`
	Required    bool              `json:"required"`
	Row         int               `json:"row"`
	Col         int               `json:"col"`
	Width       int               `json:"width"`
	Description string            `json:"description"`
	Hint        string            `json:"hint"`
	Option      map[string]any    `json:"option"`
	Logic       [][]wireCondition `json:"visible_logic,omitempty"`
}

// encodeQuestions serializes a draft already validated by PreviewDraft.
func encodeQuestions(d Draft) []wireQuestion {
	var rows []wireQuestion
	for i, q := range d.Questions {
		row := wireQuestion{ID: 1000001 + i, New: true, Kind: map[string]int{"text": 1, "multiple": 2, "single": 3}[q.Kind], Title: q.Title, Required: q.Required, Row: i + 1, Col: 1, Width: 24}
		if q.Kind == "text" {
			row.Hint = "请输入"
			row.Option = map[string]any{"multiline": false, "editable": true, "max_length": 0, "type": 0, "line_height": 4, "unique": false}
		} else {
			row.Hint = "请选择"
			var items []wireItem
			for j, v := range q.Options {
				items = append(items, wireItem{Title: v, Value: "option" + strconv.Itoa(j+1)})
			}
			row.Option = map[string]any{"direction": 0, "items": items, "type": 1, "vertical": true}
			if q.Kind == "multiple" {
				row.Option["min"] = 1
				row.Option["max"] = len(items)
			}
		}
		if cond := q.ShowIf; cond != nil {
			prev := rows[cond.Question-1]
			op := "only_choose"
			if prev.Kind == 2 {
				op = "contains"
			}
			row.Logic = [][]wireCondition{{{ID: prev.ID, Type: op, Value: "option" + strconv.Itoa(cond.Option)}}}
		}
		rows = append(rows, row)
	}
	return rows
}

func (c *Client) fillBlank(ctx context.Context, login string, blank *snapshot, d Draft, rows []wireQuestion) error {
	if len(blank.Questions) != 0 || blank.Form.ID <= 0 || blank.Form.Status == nil || *blank.Form.Status != 0 {
		return invalid("目标不是空白草稿。")
	}
	var setting, permission map[string]any
	if json.Unmarshal(blank.Detail["setting"], &setting) != nil || json.Unmarshal(blank.Detail["permission"], &permission) != nil || setting == nil || permission == nil || permission["not_allow_modify"] == true {
		return core.NewFailure(core.ErrDenied)
	}
	permission["permission"] = 0
	if d.RequireLogin {
		permission["permission"] = 1
	}
	permission["auto_record_info"] = d.RecordIdentity
	setting["only_allow_once"] = d.OnlyOnce
	setting["limit_quota"] = d.Quota > 0
	if d.Quota > 0 {
		setting["quota"] = d.Quota
	}
	setting["limit_end_time"] = d.Deadline != ""
	if d.Deadline != "" {
		setting["end_time"] = d.Deadline
	}
	id := blank.Form.ID
	path := "/" + strconv.Itoa(id)
	update := map[string]any{"id": id, "name": d.Title, "description": "", "attachment_ids": blank.Detail["attachment_ids"], "permission": permission, "setting": setting}
	if err := c.write(ctx, login, "PUT", path+"/questions", rows, nil); err != nil {
		return err
	}
	return c.write(ctx, login, "PUT", path+"/update", update, nil)
}

type Review struct {
	ID         int    `json:"id"`
	Version    string `json:"version"`
	PreviewURL string `json:"previewUrl"`
	Review     string `json:"review"`
	Draft      Draft  `json:"draft"`
}

func (s *snapshot) review(ctx context.Context, login string) (*Review, error) {
	// Only describe settings and question types that this editor can represent.
	var description string
	var attachments []json.RawMessage
	if v := s.Detail["description"]; v != nil && (json.Unmarshal(v, &description) != nil || description != "" && description != "<p>邀请您填写问卷</p>") {
		return nil, invalid("请在官网审核自定义问卷说明，未发布。")
	}
	if v := s.Detail["attachment_ids"]; v != nil && (json.Unmarshal(v, &attachments) != nil || len(attachments) > 0) {
		return nil, invalid("请在官网审核问卷附件，未发布。")
	}
	var perm struct {
		Locked        bool              `json:"not_allow_modify"`
		Users         []json.RawMessage `json:"user_names"`
		Organizations []json.RawMessage `json:"organization_ids"`
		Mode          *int              `json:"permission"`
		Record        *bool             `json:"auto_record_info"`
	}
	var cfg struct {
		ViewResults   bool              `json:"can_view_result"`
		ViewProgress  bool              `json:"can_view_progress"`
		Progress      bool              `json:"enable_progress"`
		API           bool              `json:"enable_api"`
		Subscribe     bool              `json:"subscribe_notify"`
		Disclaimer    bool              `json:"disclaimer"`
		Revoke        bool              `json:"can_revoke"`
		Organizations []json.RawMessage `json:"organization_ids"`
		Once          bool              `json:"only_allow_once"`
		Quota         int               `json:"quota"`
		Limited       bool              `json:"limit_quota"`
		End           string            `json:"end_time"`
		HasEnd        bool              `json:"limit_end_time"`
		HasStart      bool              `json:"limit_start_time"`
		Submit        bool              `json:"show_submit_btn"`
		Callback      string            `json:"callback_url"`
		Redirect      string            `json:"redirect_url"`
		Notify        string            `json:"notify_email"`
		NotifyShared  bool              `json:"notify_shared"`
		Watermark     bool              `json:"watermark_enable"`
	}
	if json.Unmarshal(s.Detail["permission"], &perm) != nil || json.Unmarshal(s.Detail["setting"], &cfg) != nil ||
		perm.Mode == nil || *perm.Mode < 0 || *perm.Mode > 1 || perm.Record == nil || perm.Locked ||
		len(perm.Users) > 0 || len(perm.Organizations) > 0 || len(cfg.Organizations) > 0 ||
		!cfg.Submit || cfg.HasStart || cfg.Callback != "" || cfg.Redirect != "" || cfg.Notify != "" ||
		cfg.NotifyShared || cfg.Watermark || cfg.ViewResults || cfg.ViewProgress || cfg.Progress || cfg.API ||
		cfg.Subscribe || cfg.Disclaimer || cfg.Revoke || !validAlias.MatchString(s.Form.Alias) {
		return nil, invalid("设置无法完整核对，请在官网审核，未发布。")
	}
	d := Draft{Title: s.Form.Name, RequireLogin: *perm.Mode == 1, RecordIdentity: *perm.Record, OnlyOnce: cfg.Once}
	if cfg.HasEnd {
		if cfg.End == "" {
			return nil, core.NewFailure(core.ErrResponse)
		}
		d.Deadline = cfg.End
	}
	if cfg.Limited {
		if cfg.Quota <= 0 {
			return nil, core.NewFailure(core.ErrResponse)
		}
		d.Quota = cfg.Quota
	}
	ids := map[int]int{}
	for i, raw := range s.Questions {
		var r wireQuestion
		if json.Unmarshal(raw, &r) != nil || r.ID <= 0 || ids[r.ID] != 0 || r.Row != i+1 || r.Col != 1 || r.Description != "" {
			return nil, invalid("不能完整核对第 %d 题。", i+1)
		}
		q := Question{Kind: map[int]string{1: "text", 2: "multiple", 3: "single"}[r.Kind], Title: r.Title, Required: r.Required}
		hint := "请选择"
		if r.Kind == 1 {
			hint = "请输入"
		}
		if r.Option == nil || r.Option["default"] != nil || r.Option["add_other"] == true || r.Option["limit_quota"] == true ||
			r.Option["unique"] == true || r.Option["multiline"] == true || r.Option["editable"] == false ||
			r.Kind == 1 && (r.Option["type"] != float64(0) || r.Option["max_length"] != float64(0)) ||
			(r.Hint != "" && r.Hint != hint) {
			return nil, invalid("第 %d 题含自定义选项，请在官网审核。", i+1)
		}
		if r.Kind != 1 {
			b, _ := json.Marshal(r.Option["items"])
			var items []wireItem
			if json.Unmarshal(b, &items) != nil {
				return nil, core.NewFailure(core.ErrResponse)
			}
			if r.Kind == 2 && (r.Option["min"] != float64(1) || r.Option["max"] != float64(len(items))) {
				return nil, invalid("第 %d 题有自定义多选数量限制，请在官网审核。", i+1)
			}
			for j, it := range items {
				if it.Value != "option"+strconv.Itoa(j+1) {
					return nil, invalid("不支持此选项格式。")
				}
				q.Options = append(q.Options, it.Title)
			}
		}
		if len(r.Logic) > 0 {
			if len(r.Logic) != 1 || len(r.Logic[0]) != 1 {
				return nil, invalid("暂不支持复合显示条件。")
			}
			cond := r.Logic[0][0]
			prev := ids[cond.ID]
			num, err := strconv.Atoi(strings.TrimPrefix(cond.Value, "option"))
			if err != nil || prev == 0 || cond.Value != "option"+strconv.Itoa(num) || !(cond.Type == "only_choose" && d.Questions[prev-1].Kind == "single" || cond.Type == "contains" && d.Questions[prev-1].Kind == "multiple") {
				return nil, invalid("无法确认第 %d 题的显示条件。", i+1)
			}
			q.ShowIf = &Condition{prev, num}
		}
		ids[r.ID] = i + 1
		d.Questions = append(d.Questions, q)
	}
	_, msg, err := PreviewDraft(ctx, d)
	if err != nil {
		return nil, err
	}
	if description != "" {
		msg += "\n\n官网默认说明 · 邀请您填写问卷"
	}
	return &Review{ID: s.Form.ID, Version: s.version(login), PreviewURL: Origin + "/q/" + s.Form.Alias + "?preview=true", Review: strings.Replace(msg, "本地草稿 · 未上传、未发布", "线上草稿 · 未发布", 1), Draft: d}, nil
}

// An omitted revision means "publish current". An explicitly supplied
// empty string or null must never silently opt into that behavior.
type Revision string

func (v *Revision) UnmarshalJSON(raw []byte) error {
	var s string
	if json.Unmarshal(raw, &s) != nil || s == "" {
		return invalid("版本编号不能为空。")
	}
	*v = Revision(s)
	return nil
}

type PublishQuery struct {
	ID      int      `json:"id" jsonschema:"本人要发布的未发布问卷编号。"`
	Version Revision `json:"version,omitempty" jsonschema:"可选。传入 review_sjtu_questionnaire 返回的版本时，草稿或登录会话有变化将停止发布。省略则发布当前版本。"`
}

type Published struct {
	ID  int    `json:"id"`
	URL string `json:"url"`
}

func formatReview(out *Review) string {
	return fmt.Sprintf("%s\n问卷 #%d\n预览 %s\n版本 %s", out.Review, out.ID, out.PreviewURL, out.Version)
}

func (c *Client) Review(ctx context.Context, q Query) (*Review, string, error) {
	if q.ID <= 0 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	out, err := core.WithCredential(ctx, c.Store, core.ServiceWJ, core.ValidateToken, func(token, login string) (*Review, error) {
		s, err := c.readDraft(ctx, token, q.ID)
		if err != nil {
			return nil, err
		}
		return s.review(ctx, login)
	})
	if err != nil {
		return nil, "", err
	}
	return out, formatReview(out), nil
}

// Compare the saved content directly, not just the human-readable preview.
func (d Draft) matches(saved Draft) bool {
	if d.Deadline != "" && saved.Deadline != "" {
		a, _ := time.Parse(time.RFC3339, d.Deadline)
		b, _ := time.Parse(time.RFC3339, saved.Deadline)
		if a.Equal(b) {
			saved.Deadline = d.Deadline
		}
	}
	expected, _ := json.Marshal(d)
	actual, _ := json.Marshal(saved)
	return bytes.Equal(expected, actual)
}

func (c *Client) Create(ctx context.Context, d Draft) (*Review, string, error) {
	_, _, err := PreviewDraft(ctx, d)
	if err != nil {
		return nil, "", err
	}
	if d.Deadline != "" {
		end, _ := time.Parse(time.RFC3339, d.Deadline)
		if !end.After(c.Time()) {
			return nil, "", invalid("截止时间已过。")
		}
	}
	rows := encodeQuestions(d)
	out, err := core.WithCredential(ctx, c.Store, core.ServiceWJ, core.ValidateToken, func(token, login string) (*Review, error) {
		unlock, err := c.lockWrites()
		if err != nil {
			return nil, err
		}
		defer unlock()
		before, err := c.owned(ctx, token)
		if err != nil {
			return nil, err
		}
		for _, s := range before {
			if s.Name == shared.CleanField(d.Title) && s.Status == "未发布" {
				return nil, invalid("已存在同名草稿，请先核对问卷 #%d。", s.ID)
			}
		}
		const uncertain = "无法确认创建结果，请先查看问卷列表，不要重复创建。"
		id, err := c.createBlank(ctx, login)
		if err != nil {
			return nil, &core.Failure{Code: core.SafeFailure(err).Code, Message: uncertain}
		}
		for _, s := range before {
			if s.ID == id {
				return nil, &core.Failure{Code: core.ErrResponse, Message: uncertain}
			}
		}
		partial := &core.Failure{Code: core.ErrResponse, Message: fmt.Sprintf("已新建 #%d，但未能验证全部内容。请在官网检查草稿，勿重复创建。", id)}
		blank, err := c.readDraft(ctx, token, id)
		if err != nil || c.fillBlank(ctx, login, blank, d, rows) != nil {
			return nil, partial
		}
		saved, err := c.readDraft(ctx, token, id)
		if err != nil {
			return nil, partial
		}
		review, err := saved.review(ctx, login)
		if err != nil {
			return nil, partial
		}
		if !d.matches(review.Draft) {
			return nil, partial
		}
		return review, nil
	})
	if err != nil {
		return nil, "", err
	}
	return out, formatReview(out), nil
}

func (c *Client) Publish(ctx context.Context, q PublishQuery) (*Published, string, error) {
	if q.ID <= 0 || q.Version != "" && len(q.Version) != 64 {
		return nil, "", invalid("请核对问卷编号和可选的版本编号。")
	}
	out, err := core.WithCredential(ctx, c.Store, core.ServiceWJ, core.ValidateToken, func(token, login string) (*Published, error) {
		unlock, err := c.lockWrites()
		if err != nil {
			return nil, err
		}
		defer unlock()
		snap, err := c.readDraft(ctx, token, q.ID)
		if err != nil {
			return nil, err
		}
		if q.Version != "" && snap.version(login) != string(q.Version) {
			return nil, invalid("草稿或登录会话已变化，未发布。请重新审核。")
		}
		review, err := snap.review(ctx, login)
		if err != nil {
			return nil, err
		}
		if review.Draft.Deadline != "" {
			end, _ := time.Parse(time.RFC3339, review.Draft.Deadline)
			if !end.After(c.Time()) {
				return nil, invalid("截止时间已过，未发布。")
			}
		}
		var alias string
		err = c.write(ctx, login, "POST", "/"+strconv.Itoa(q.ID)+"/release", nil, &alias)
		if err != nil || alias != snap.Form.Alias {
			return nil, &core.Failure{Code: core.ErrResponse, Message: "发布结果不确定，请先核对问卷状态，勿重复发布。"}
		}
		return &Published{ID: q.ID, URL: Origin + "/q/" + alias}, nil
	})
	if err != nil {
		return nil, "", err
	}
	return out, fmt.Sprintf("问卷 #%d 已发布，填写链接 %s", out.ID, out.URL), nil
}
