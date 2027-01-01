package core

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// Mirror the four filters used by the official My Exams table. The caller must
// obtain the student ID from the authenticated app, never a CLI/MCP argument.
var graduateExamStudentID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func graduateExamForm(term, student string, page int) (url.Values, error) {
	if !graduateExamStudentID.MatchString(student) || page < 1 || page > 10000 {
		return nil, NewFailure(ErrInvalidData)
	}
	type filter struct {
		Name    string  `json:"name"`
		Caption string  `json:"caption"`
		Builder string  `json:"builder"`
		Link    string  `json:"linkOpt"`
		Value   *string `json:"value"`
	}
	published := "1"
	settings, err := json.Marshal([]filter{
		{"XNXQDM", "学年学期代码", "equal", "AND", &term},
		{"SFFBKSAP", "是否发布考试安排", "equal", "AND", &published},
		{"XH", "学号", "equal", "AND", &student},
		{"KSAPWID", "考试安排WID", "notEqual", "AND", nil},
	})
	if err != nil {
		return nil, NewFailure(ErrInvalidData)
	}
	return url.Values{"querySetting": {string(settings)}, "pageSize": {strconv.Itoa(GraduateExamPageSize)}, "pageNumber": {strconv.Itoa(page)}}, nil
}

const GraduateExamPageSize = 10

const (
	graduateExamEntry = GraduateOrigin + "/gsapp/sys/wdksapp/*default/index.do?THEME=indigo&EMAP_LANG=zh"
	graduateExamURL   = GraduateOrigin + "/gsapp/sys/wdksapp/modules/ksxxck/wdksxxcx.do"
)

// Parse the observed app declaration, never evaluate JavaScript.
var (
	graduateExamMeta     = regexp.MustCompile(`^\s*var\s+pageMeta\s*=\s*`)
	graduateExamMetaRef  = regexp.MustCompile(`^\s*;\s*var\s+userId\s*=\s*pageMeta\.params\.USERID\s*;`)
	graduateExamIdentity = regexp.MustCompile(`^\s*var\s+userId\s*=\s*(?:"([A-Za-z0-9_-]{1,64})"|'([A-Za-z0-9_-]{1,64})'|([1-9][0-9]{0,63}))\s*(?:[;,]|$)`)
)

func readGraduateMetaField(d *json.Decoder, name string, read func() error) error {
	bad := NewFailure(ErrInvalidData)
	t, err := d.Token()
	if err != nil || t != json.Delim('{') {
		return bad
	}
	found := false
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return bad
		}
		if key == name {
			if found || read() != nil {
				return bad
			}
			found = true
		} else {
			var discard json.RawMessage
			if d.Decode(&discard) != nil {
				return bad
			}
		}
	}
	t, err = d.Token()
	if err != nil || t != json.Delim('}') || !found {
		return bad
	}
	return nil
}
func graduateExamScriptOwner(script string) (string, error) {
	if prefix := graduateExamMeta.FindStringIndex(script); prefix != nil {
		d := json.NewDecoder(strings.NewReader(script[prefix[1]:]))
		var owner string
		err := readGraduateMetaField(d, "params", func() error { return readGraduateMetaField(d, "USERID", func() error { return d.Decode(&owner) }) })
		if err != nil || !graduateExamStudentID.MatchString(owner) {
			return "", NewFailure(ErrInvalidData)
		}
		rest := script[prefix[1]+int(d.InputOffset()):]
		ref := graduateExamMetaRef.FindStringIndex(rest)
		if ref == nil {
			return "", NewFailure(ErrInvalidData)
		}
		if m := graduateExamIdentity.FindStringSubmatch(rest[ref[1]:]); m != nil && m[1]+m[2]+m[3] != owner {
			return "", NewFailure(ErrInvalidData)
		}
		return owner, nil
	}
	owner := ""
	for {
		m := graduateExamIdentity.FindStringSubmatchIndex(script)
		if m == nil {
			break
		}
		id := ""
		for i := 2; i < len(m); i += 2 {
			if m[i] >= 0 {
				id += script[m[i]:m[i+1]]
			}
		}
		if owner != "" && owner != id {
			return "", NewFailure(ErrInvalidData)
		}
		owner = id
		script = script[m[1]:]
	}
	return owner, nil
}
func graduateExamOwner(raw []byte) (string, error) {
	doc, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return "", NewFailure(ErrInvalidData)
	}
	owner := ""
	for node := range doc.Descendants() {
		if node.Type != html.ElementNode || node.Data != "script" {
			continue
		}
		if slices.ContainsFunc(node.Attr, func(a html.Attribute) bool {
			return a.Key == "src" || a.Key == "type" && a.Val != "" && a.Val != "text/javascript" && a.Val != "application/javascript"
		}) {
			continue
		}
		if node.FirstChild == nil || node.FirstChild.Type != html.TextNode {
			continue
		}
		inert := false
		for parent := node.Parent; parent != nil; parent = parent.Parent {
			if parent.Data == "template" || parent.Data == "noscript" {
				inert = true
				break
			}
		}
		if inert {
			continue
		}
		id, err := graduateExamScriptOwner(node.FirstChild.Data)
		if err != nil || id != "" && owner != "" && owner != id {
			return "", NewFailure(ErrInvalidData)
		}
		if id != "" {
			owner = id
		}
	}
	if owner == "" {
		return "", NewFailure(ErrInvalidData)
	}
	return owner, nil
}
func graduateExamFailure(stage string, err error) error {
	code := SafeFailure(err).Code
	message := "请稍后重试，或到 https://yjs.sjtu.edu.cn/ 核对。"
	switch code {
	case ErrDenied:
		message = "访问被拒绝，请到研究生应用管理平台核对当前身份和“我的考试”访问权限。"
	case ErrExpired, ErrSignedOut:
		message = "请按原身份重新登录 SJTU-MCP 教务系统后重试。"
	}
	return &Failure{Code: code, Message: "研究生考试查询失败（" + stage + "）。" + message}
}

// GraduateExamPage reads a single page of the signed-in student's published
// examinations. It does not persist the graduate portal's temporary cookies.
// The owner is returned only to the service layer to check the response scope.
func GraduateExamPage(ctx context.Context, client *http.Client, jar *CookieJar, term string, page int) (raw []byte, owner string, err error) {
	if page < 1 || page > 10000 {
		return nil, "", NewFailure(ErrUsage)
	}
	manual := NewManualHTTPClient()
	if client != nil {
		manual.Transport, manual.Timeout = client.Transport, client.Timeout
	}
	jar = jar.Clone()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var pageStage string
	var fromCallback bool
	entry, _ := url.Parse(graduateExamEntry)
	readApp := func(resp *http.Response, target *url.URL) error {
		fromCallback = target.Path != entry.Path
		data, err := ReadBodyLimit(resp.Body, 4<<20, ErrInvalidData)
		if err != nil {
			pageStage = "读取考试应用页面"
			return err
		}
		if loginFormPattern.Match(data) {
			pageStage = "考试应用登录"
			return NewFailure(ErrExpired)
		}
		owner, err = graduateExamOwner(data)
		if err != nil {
			pageStage = "识别本人身份"
		}
		return err
	}
	err = visitSchoolPortalPage(ctx, manual, jar, GraduateOrigin, graduateExamEntry, readApp)
	if err != nil && fromCallback && pageStage == "识别本人身份" {
		pageStage = ""
		err = visitSchoolPortalPage(ctx, manual, jar, GraduateOrigin, graduateExamEntry, readApp)
	}
	if err != nil {
		if pageStage == "" {
			pageStage = "考试应用认证"
		}
		return nil, "", graduateExamFailure(pageStage, err)
	}
	form, err := graduateExamForm(term, owner, page)
	if err != nil {
		return nil, "", graduateExamFailure("构造考试请求", err)
	}
	target, err := schoolURL(graduateExamURL, "", GraduateOrigin)
	if err != nil {
		return nil, "", err
	}
	headers := http.Header{
		"X-Requested-With": {"XMLHttpRequest"},
		"Content-Type":     {"application/x-www-form-urlencoded; charset=UTF-8"},
		"Referer":          {graduateExamEntry},
		"Origin":           {GraduateOrigin},
	}
	data, err := schoolRequest(ctx, manual, jar, http.MethodPost, target, headers, form.Encode(), 4<<20, ErrInvalidData)
	if err != nil {
		return nil, "", graduateExamFailure("考试数据请求", err)
	}
	if !json.Valid(data) {
		return nil, "", graduateExamFailure("考试数据不是 JSON", NewFailure(ErrInvalidData))
	}
	return data, owner, nil
}
