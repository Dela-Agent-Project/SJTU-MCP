package services

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

func jcourseFixture(t *testing.T, transport rtFunc) *Client {
	t.Helper()
	store := &core.Store{HomeDir: t.TempDir(), Keyring: newFakeRing()}
	if err := store.SaveToken(t.Context(), core.ServiceJCourse, "fixture-jcourse"); err != nil {
		t.Fatal(err)
	}
	client := core.NewManualHTTPClient()
	client.Transport = rtFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.URL.Scheme != "https" || r.URL.Host != "course.sjtu.plus" || !strings.HasPrefix(r.URL.Path, "/api/") || r.Header.Get("Authorization") != "Bearer fixture-jcourse" || r.Header.Get("Cookie") != "" || strings.Contains(r.URL.String(), "fixture-jcourse") {
			t.Fatal("unexpected jCourse request")
		}
		return transport(r)
	})
	return &Client{Store: store, HTTP: client}
}

func TestJCourseHotAndTrend(t *testing.T) {
	c := jcourseFixture(t, func(r *http.Request) (*http.Response, error) {
		switch r.URL.RequestURI() {
		case "/api/course/hot?limit=5&period=week":
			return jsonResp(200, `{"period":"week","period_key":"2026-53","items":[
			{"score":121,"course":{"id":8,"code":"CS","name":"程序设计","rating":{"avg":3.5,"count":2,"score":1.2},"main_teacher":{"id":1,"name":"老师"},"my_review":"secret-marker"}},
			{"score":42,"course":{"id":9,"name":"测试","rating":{"count":0,"avg":0}}}]}`), nil
		case "/api/course/hot?limit=1&period=month":
			return jsonResp(200, `{"period":"month","period_key":"2027-01","items":[]}`), nil
		case "/api/course/8/review/trend":
			return jsonResp(200, `[{"semester":"2025-2026-1","avg":4.5,"count":2,"my_vote":"secret-marker"},{"semester":"2025-2026-2","avg":4.25,"count":8}]`), nil
		default:
			t.Fatal(r.URL)
			return nil, nil
		}
	})
	list, text, err := c.JCourseHot(t.Context(), JCourseHotQuery{})
	raw, _ := json.Marshal(list)
	if err != nil || len(list.Items) != 2 || list.Items[0].ActivityScore != 121 || list.Items[1].Course.Average != nil || !strings.Contains(text, "活跃分 121") || !strings.Contains(text, "评分 3.50 / 5（2 条）") || strings.Contains(text+string(raw), "secret-marker") {
		t.Fatal(list, text, err)
	}
	list, text, err = c.JCourseHot(t.Context(), JCourseHotQuery{Period: "month", Limit: new(1)})
	if err != nil || len(list.Items) != 0 || !strings.Contains(text, "月榜") {
		t.Fatal(list, text, err)
	}
	p, text, err := c.JCourseTrend(t.Context(), 8)
	raw, _ = json.Marshal(p)
	if err != nil || len(p.Items) != 2 || p.Items[0].Average != 4.5 || p.URL != jcourseOrigin+"/course/8" || !strings.Contains(text, "4.25 / 5（8 条）") || strings.Contains(text+string(raw), "secret-marker") {
		t.Fatal(p, text, err)
	}
}

func TestJCourseTrendArgumentsAndErrors(t *testing.T) {
	body, calls := "", 0
	c := jcourseFixture(t, func(r *http.Request) (*http.Response, error) { calls++; return jsonResp(200, body), nil })
	for _, q := range []JCourseHotQuery{{Period: "daily"}, {Limit: new(0)}, {Limit: new(51)}} {
		if _, _, err := c.JCourseHot(t.Context(), q); !core.IsFailureCode(err, core.ErrUsage) || calls != 0 {
			t.Fatal(err, calls)
		}
	}
	if _, _, err := c.JCourseTrend(t.Context(), 0); !core.IsFailureCode(err, core.ErrUsage) || calls != 0 {
		t.Fatal(err, calls)
	}
	for _, s := range []string{`{}`, `{"period":"month","period_key":"2025-01","items":[]}`, `{"period":"week","period_key":"2025-57","items":[]}`,
		`{"period":"week","period_key":"2025-01","items":[{"course":{"id":1,"name":"x"}}]}`,
		`{"period":"week","period_key":"2025-01","items":[{"course":{"id":1,"name":"x","rating":{"count":2}},"score":1}]}`,
		`{"period":"week","period_key":"2025-01","items":[{"course":{"id":1,"name":"x","rating":{"count":2,"avg":6}},"score":1}]}`} {
		body = s
		if p, text, err := c.JCourseHot(t.Context(), JCourseHotQuery{}); !core.IsFailureCode(err, core.ErrResponse) || p != nil || text != "" {
			t.Fatal(p, text, err)
		}
	}
	for _, s := range []string{`{}`, `[{"semester":"学期","avg":5.5,"count":1}]`, `[{"semester":"a","avg":4,"count":1},{"semester":"a","avg":3,"count":1}]`} {
		body = s
		if p, _, err := c.JCourseTrend(t.Context(), 1); !core.IsFailureCode(err, core.ErrResponse) || p != nil {
			t.Fatal(p, err)
		}
	}
	for _, s := range []string{`[]`, `null`} {
		body = s
		if p, text, err := c.JCourseTrend(t.Context(), 1); err != nil || len(p.Items) != 0 || !strings.Contains(text, "未返回分学期评价") {
			t.Fatal(p, text, err)
		}
	}
}
