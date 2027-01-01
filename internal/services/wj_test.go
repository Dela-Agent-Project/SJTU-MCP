package services

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

func TestWJAccountReadOnly(t *testing.T) {
	ctx := t.Context()
	store := &core.Store{HomeDir: t.TempDir(), Keyring: newFakeRing()}
	details := 0
	c := &Client{Store: store, HTTP: &http.Client{Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.Header.Get("Auth") != "wj-test" || r.Header.Get("Cookie") != "" || r.URL.Host != "wj.sjtu.edu.cn" || r.URL.Scheme != "https" {
			t.Fatal("unexpected request")
		}
		switch r.URL.RequestURI() {
		case "/api/v1/manage/user/profile":
			return jsonResp(200, `{"success":true,"data":{"role":0,"user_name":"private-marker"}}`), nil
		case "/api/v1/manage/questionnaire/created?archive=0":
			return jsonResp(200, `{"success":true,"data":{"archived_group":[{"id":8,"status":2,"name":"旧问卷"}],"unarchived":[{"id":7,"status":0,"submit_count":0,"name":"教务统计","owner":"private-marker"}]}}`), nil
		case "/api/v1/manage/questionnaire/created/7/get":
			details++
			return jsonResp(200, `{"success":true,"data":{"id":7,"status":0,"name":"教务统计","alias":"abc_DEF","permission":{"accounts":["private-marker"]}}}`), nil
		default:
			t.Fatal("unexpected endpoint")
		}
		return nil, nil
	})}}
	if _, _, err := c.ListWJ(ctx, WJListQuery{}); !core.IsFailureCode(err, core.ErrSignedOut) {
		t.Fatal(err)
	}
	if err := c.LoginToken(ctx, core.ServiceWJ, "wj-test"); err != nil {
		t.Fatal(err)
	}
	list, msg, err := c.ListWJ(ctx, WJListQuery{})
	if err != nil || list.Total != 2 || list.Items[0].Submissions != nil || !strings.Contains(msg, "回收数未知") || !strings.Contains(msg, "已回收 0 份") {
		t.Fatal(list, msg, err)
	}
	match, _, err := c.ListWJ(ctx, WJListQuery{Query: "教务"})
	if err != nil || match.Total != 1 || match.Items[0].ID != 7 {
		t.Fatal(match, err)
	}
	if _, _, err := c.GetWJ(ctx, WJQuery{ID: 99}); !core.IsFailureCode(err, core.ErrNotFound) || details != 0 {
		t.Fatal(err)
	}
	d, txt, err := c.GetWJ(ctx, WJQuery{ID: 7})
	if err != nil || d.PreviewURL != WJOrigin+"/q/abc_DEF?preview=true" || d.Form.Status != "未发布" || details != 1 {
		t.Fatal(d, txt, err)
	}
	raw, _ := json.Marshal([]any{d, list})
	if strings.Contains(string(raw)+txt+msg, "private-marker") {
		t.Fatal("private field exposed")
	}
}

func TestWJInvalidResponses(t *testing.T) {
	for _, tc := range []struct {
		code int
		body string
		want core.FailureCode
	}{
		{401, "{}", core.ErrExpired}, {403, "{}", core.ErrDenied}, {302, "{}", core.ErrNetwork},
		{200, `{"success":false,"message":"private-marker","data":[]}`, core.ErrResponse},
		{200, `{"success":true,"data":null}`, core.ErrResponse},
		{200, `{"success":true,"data":[{"id":7}]}`, core.ErrResponse},
		{200, `{"success":true,"data":{"other":[]}}`, core.ErrResponse},
	} {
		calls := 0
		c := &Client{HTTP: &http.Client{Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.URL.Host != "wj.sjtu.edu.cn" {
				t.Fatal("followed redirect")
			}
			res := jsonResp(tc.code, tc.body)
			res.Header.Set("Location", "https://example.org/")
			return res, nil
		})}}
		_, err := c.wjOwned(t.Context(), "dummy")
		if !core.IsFailureCode(err, tc.want) || calls != 1 || strings.Contains(err.Error(), "private-marker") {
			t.Fatal(tc, err)
		}
	}
}

func TestWJPreview(t *testing.T) {
	d := WJDraft{Title: "毕业去向", RequireLogin: true, RecordIdentity: true, OnlyOnce: true, Questions: []WJQuestion{
		{Title: "去向", Kind: "single", Required: true, Options: []string{"升学", "就业"}},
		{Title: "学校", Kind: "text", ShowIf: &WJCondition{1, 1}},
		{Title: "需要哪些支持", Kind: "multiple", Options: []string{"咨询", "资料"}},
	}}
	d.Deadline = "2027-03-05T09:00:00Z"
	p, txt, err := PreviewWJ(t.Context(), d)
	if err != nil || !p.LocalOnly || !strings.Contains(txt, "选中「升学」时显示") || !strings.Contains(txt, "自动记录姓名") {
		t.Fatal(txt, err)
	}
	if !strings.Contains(txt, "2027-03-05 17:00:00") {
		t.Fatal(txt)
	}
	for _, bad := range []WJQuestion{
		{Title: "学校", Kind: "text", ShowIf: &WJCondition{2, 1}},
		{Title: "学校", Kind: "text", ShowIf: &WJCondition{1, 3}},
		{Title: "学校", Kind: "text", ShowIf: &WJCondition{0, 1}},
		{Title: "重复", Kind: "multiple", Options: []string{"Ａ", "a"}},
		{Title: "<b>标题</b>", Kind: "text"}, {Title: "未知", Kind: "unknown"}, {Title: "坏\n标题", Kind: "text"},
	} {
		copyDraft := d
		copyDraft.Questions = []WJQuestion{d.Questions[0], bad}
		if _, _, err := PreviewWJ(t.Context(), copyDraft); !core.IsFailureCode(err, core.ErrUsage) {
			t.Fatal(bad)
		}
	}
	d.RecordIdentity = false
	if _, _, err := PreviewWJ(t.Context(), d); !core.IsFailureCode(err, core.ErrUsage) {
		t.Fatal("invalid collection settings accepted")
	}
}
