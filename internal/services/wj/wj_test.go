package wj

import (
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
)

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
		c := &Client{Session: account.Session{HTTP: &http.Client{Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.URL.Host != "wj.sjtu.edu.cn" {
				t.Fatal("followed redirect")
			}
			res := servicetest.JSON(tc.code, tc.body)
			res.Header.Set("Location", "https://example.org/")
			return res, nil
		})}}}
		_, err := c.owned(t.Context(), "dummy")
		if !core.IsFailureCode(err, tc.want) || calls != 1 || strings.Contains(err.Error(), "private-marker") {
			t.Fatal(tc, err)
		}
	}
}

func TestWJPreview(t *testing.T) {
	d := Draft{Title: "毕业去向", RequireLogin: true, RecordIdentity: true, OnlyOnce: true, Questions: []Question{
		{Title: "去向", Kind: "single", Required: true, Options: []string{"升学", "就业"}},
		{Title: "学校", Kind: "text", ShowIf: &Condition{1, 1}},
		{Title: "需要哪些支持", Kind: "multiple", Options: []string{"咨询", "资料"}},
	}}
	d.Deadline = "2027-03-05T09:00:00Z"
	p, txt, err := PreviewDraft(t.Context(), d)
	if err != nil || !p.LocalOnly || !strings.Contains(txt, "选中「升学」时显示") || !strings.Contains(txt, "自动记录姓名") {
		t.Fatal(txt, err)
	}
	if !strings.Contains(txt, "2027-03-05 17:00:00") {
		t.Fatal(txt)
	}
	for _, bad := range []Question{
		{Title: "学校", Kind: "text", ShowIf: &Condition{2, 1}},
		{Title: "学校", Kind: "text", ShowIf: &Condition{1, 3}},
		{Title: "学校", Kind: "text", ShowIf: &Condition{0, 1}},
		{Title: "重复", Kind: "multiple", Options: []string{"Ａ", "a"}},
		{Title: "<b>标题</b>", Kind: "text"}, {Title: "未知", Kind: "unknown"}, {Title: "坏\n标题", Kind: "text"},
	} {
		copyDraft := d
		copyDraft.Questions = []Question{d.Questions[0], bad}
		if _, _, err := PreviewDraft(t.Context(), copyDraft); !core.IsFailureCode(err, core.ErrUsage) {
			t.Fatal(bad)
		}
	}
	d.RecordIdentity = false
	if _, _, err := PreviewDraft(t.Context(), d); !core.IsFailureCode(err, core.ErrUsage) {
		t.Fatal("invalid collection settings accepted")
	}
}
