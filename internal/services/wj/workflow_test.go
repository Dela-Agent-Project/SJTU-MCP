package wj_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/wj"
)

func TestWJAccountReadOnly(t *testing.T) {
	ctx := t.Context()
	store := &core.Store{HomeDir: t.TempDir(), Keyring: servicetest.NewKeyring()}
	details := 0
	c := &services.Client{Store: store, HTTP: &http.Client{Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.Header.Get("Auth") != "wj-test" || r.Header.Get("Cookie") != "" || r.URL.Host != "wj.sjtu.edu.cn" || r.URL.Scheme != "https" {
			t.Fatal("unexpected request")
		}
		switch r.URL.RequestURI() {
		case "/api/v1/manage/user/profile":
			return servicetest.JSON(200, `{"success":true,"data":{"role":0,"user_name":"private-marker"}}`), nil
		case "/api/v1/manage/questionnaire/created?archive=0":
			return servicetest.JSON(200, `{"success":true,"data":{"archived_group":[{"id":8,"status":2,"name":"旧问卷"}],"unarchived":[{"id":7,"status":0,"submit_count":0,"name":"教务统计","owner":"private-marker"}]}}`), nil
		case "/api/v1/manage/questionnaire/created/7/get":
			details++
			return servicetest.JSON(200, `{"success":true,"data":{"id":7,"status":0,"name":"教务统计","alias":"abc_DEF","permission":{"accounts":["private-marker"]}}}`), nil
		default:
			t.Fatal("unexpected endpoint")
		}
		return nil, nil
	})}}
	if _, _, err := c.WJ().List(ctx, wj.ListQuery{}); !core.IsFailureCode(err, core.ErrSignedOut) {
		t.Fatal(err)
	}
	if err := c.LoginToken(ctx, core.ServiceWJ, "wj-test"); err != nil {
		t.Fatal(err)
	}
	list, msg, err := c.WJ().List(ctx, wj.ListQuery{})
	if err != nil || list.Total != 2 || list.Items[0].Submissions != nil || !strings.Contains(msg, "回收数未知") || !strings.Contains(msg, "已回收 0 份") {
		t.Fatal(list, msg, err)
	}
	match, _, err := c.WJ().List(ctx, wj.ListQuery{Query: "教务"})
	if err != nil || match.Total != 1 || match.Items[0].ID != 7 {
		t.Fatal(match, err)
	}
	if _, _, err := c.WJ().Get(ctx, wj.Query{ID: 99}); !core.IsFailureCode(err, core.ErrNotFound) || details != 0 {
		t.Fatal(err)
	}
	d, txt, err := c.WJ().Get(ctx, wj.Query{ID: 7})
	if err != nil || d.PreviewURL != wj.Origin+"/q/abc_DEF?preview=true" || d.Form.Status != "未发布" || details != 1 {
		t.Fatal(d, txt, err)
	}
	raw, _ := json.Marshal([]any{d, list})
	if strings.Contains(string(raw)+txt+msg, "private-marker") {
		t.Fatal("private field exposed")
	}
}
