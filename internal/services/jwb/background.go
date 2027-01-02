package jwb

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"regexp"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

const (
	JWBPortal = "https://my.sjtu.edu.cn"
	JWBOrigin = "https://form.sjtu.edu.cn"
	jwbPath   = JWBOrigin + "/infoplus/form/"
)

var (
	processCode   = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)
	reviewPattern = regexp.MustCompile(`^https://form\.sjtu\.edu\.cn/infoplus/form/[0-9]+/render$`)
)

func JWBTarget(target string) (string, error) {
	if processCode.MatchString(target) {
		return jwbPath + target + "/start", nil
	}
	target = strings.TrimSuffix(target, "/")
	if reviewPattern.MatchString(target) {
		return target, nil
	}
	if path, ok := strings.CutPrefix(target, jwbPath); ok {
		if code, ok := strings.CutSuffix(path, "/start"); ok && processCode.MatchString(code) {
			return target, nil
		}
	}
	return "", &core.Failure{Code: core.ErrUsage, Message: "请提供流程代码或不含参数的 InfoPlus 表单直链。"}
}

type Access struct {
	Action      string `json:"action" jsonschema:"login 本人登录，open 打开事项，begin 确认已读须知并开始办理，release 释放当前页。"`
	Target      string `json:"target,omitempty" jsonschema:"open 时传流程代码或 InfoPlus 直链，与 serviceName 二选一。"`
	ServiceName string `json:"serviceName,omitempty" jsonschema:"办事大厅中的准确事项名称。"`
	Category    string `json:"category,omitempty" jsonschema:"可选的事项分类，仅配合 serviceName。"`
	SessionID   string `json:"sessionId,omitempty" jsonschema:"begin 和 release 须传回当前 sessionId。"`
}

func (q Access) Validate() error {
	noTarget := q.Target == "" && q.ServiceName == "" && q.Category == ""
	validName := func(s string) bool {
		return s != "" && utf8.ValidString(s) && strings.TrimSpace(s) == s && utf8.RuneCountInString(s) <= 128 &&
			!strings.ContainsFunc(s, func(r rune) bool { return unicode.IsControl(r) || shared.IsBidiControl(r) })
	}
	switch q.Action {
	case "login":
		if noTarget && q.SessionID == "" {
			return nil
		}
	case "begin", "release":
		if noTarget && q.SessionID != "" {
			return nil
		}
	case "open":
		if q.SessionID != "" {
			break
		}
		if q.ServiceName == "" && q.Category == "" {
			_, err := JWBTarget(q.Target)
			return err
		}
		if q.Target == "" && validName(q.ServiceName) && (q.Category == "" || validName(q.Category)) {
			return nil
		}
	}
	return &core.Failure{Code: core.ErrUsage, Message: "请核对 action。open 需要事项名或流程入口，begin 和 release 只接受当前 sessionId。"}
}

type PageStatus struct {
	Status    string `json:"status"`
	SessionID string `json:"sessionId,omitempty"`
	ReviewURL string `json:"reviewUrl,omitempty"`
}

type AccessResult struct {
	PageStatus
	Title  string `json:"title,omitempty"`
	Notice string `json:"notice,omitempty"`
}

type JWB struct {
	Background func(context.Context, JWBRequest) (*JWBResult, error)
	mu         sync.Mutex
	page       PageStatus
	snapshot   string
	fields     map[string]JWBField
}

func reply[T any](out T, message string) (*T, string, error) {
	data, _ := json.Marshal(out)
	return &out, message + "\n" + string(data), nil
}

var statusText = map[string]string{
	"busy":               "交我办会话正在使用。",
	"login_required":     "请本人登录交我办。",
	"ambiguous_entry":    "有多个匹配的事项。",
	"entry_not_found":    "未找到指定分类或事项。",
	"unsupported_entry":  "无法识别办事入口。",
	"portal_unavailable": "无法确认交我办大厅状态。",
	"target_changed":     "实际页面与指定流程或任务不符。",
	"unsupported_notice": "暂不支持此须知页，未开始办理。",
	"notice_changed":     "须知或办理入口已变化。",
	"not_editable":       "未识别为本人可填写的节点。",
	"fields_unavailable": "未读到支持的可编辑字段。",
	"stale":              "页面或字段已变化。",
	"unverified":         "无法确认是否已生成待办，请先在交我办核对。",
	"unsupported":        "当前操作或页面暂不支持。",
	"invalid":            "字段格式无效。",
	"no_save":            "未找到唯一的独立暂存入口。",
}

func (j *JWB) Access(ctx context.Context, q Access) (*AccessResult, string, error) {
	if err := q.Validate(); err != nil {
		return nil, "", err
	}
	j.mu.Lock()
	defer j.mu.Unlock()

	id := j.page.SessionID
	switch q.Action {
	case "login", "open":
		if id != "" {
			return nil, "", &core.Failure{Code: core.ErrBusy, Message: "请先核对并释放当前交我办表单。"}
		}
		id = rand.Text()
	case "begin", "release":
		if q.SessionID != id || q.Action == "begin" && j.page.Status != "notice" {
			return nil, "", &core.Failure{Code: core.ErrChanged, Message: "当前会话或须知已变化。"}
		}
		if q.Action == "begin" {
			// A lost response must not authorize another start.
			j.page.Status = "starting"
		}
	}
	j.snapshot, j.fields = "", nil
	r, err := j.Background(ctx, JWBRequest{Op: "access", Access: &q, SessionID: id})
	if err != nil || r == nil {
		if q.Action == "release" {
			j.page = PageStatus{}
		}
		return nil, "", &core.Failure{Code: core.ErrWebView, Message: "未确认操作结果。请在交我办核对，勿重复发起。"}
	}

	out := AccessResult{PageStatus: PageStatus{Status: r.Status}}
	msg := statusText[r.Status]
	switch r.Status {
	case "opened", "notice":
		if r.SessionID != id || r.Title == "" || len(r.Title) > 1024 || (q.Action != "open" && q.Action != "begin") {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		target := strings.TrimSuffix(q.Target, "/")
		if reviewPattern.MatchString(target) && r.ReviewURL != target {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		if r.Status == "notice" {
			if q.Action != "open" || r.Notice == "" || len(r.Notice) > 24000 || r.ReviewURL != "" {
				return nil, "", core.NewFailure(core.ErrResponse)
			}
			out.Notice = r.Notice
			msg = "尚未开始办理。请本人阅读以下校方须知。"
		} else {
			if !reviewPattern.MatchString(r.ReviewURL) {
				return nil, "", core.NewFailure(core.ErrResponse)
			}
			msg = "已打开填写页。"
		}
		out.SessionID, out.Title, out.ReviewURL = id, r.Title, r.ReviewURL
		j.page = out.PageStatus
	case "released":
		if q.Action != "release" {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		j.page = PageStatus{}
		msg = "已释放当前页，学校记录不变。"
	case "ready":
		if q.Action != "login" {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		msg = "已连接交我办。"
	default:
		if msg == "" {
			out.Status = "unsupported"
			msg = statusText[out.Status]
		}
		out.SessionID = j.page.SessionID
	}
	return reply(out, msg)
}
