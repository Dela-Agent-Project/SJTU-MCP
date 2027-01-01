package canvas

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
)

func canvasFixture(t *testing.T, transport servicetest.Transport) *Client {
	t.Helper()
	store := &core.Store{HomeDir: t.TempDir(), Keyring: servicetest.NewKeyring()}
	if err := store.SaveToken(t.Context(), core.ServiceCanvas, "fixture-canvas"); err != nil {
		t.Fatal(err)
	}
	client := core.NewManualHTTPClient()
	client.Transport = servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.URL.Scheme != "https" || r.URL.Host != "oc.sjtu.edu.cn" || !strings.HasPrefix(r.URL.Path, "/api/v1/") ||
			r.Header.Get("Authorization") != "Bearer fixture-canvas" || r.Header.Get("Cookie") != "" || strings.Contains(r.URL.String(), "fixture-canvas") {
			t.Fatalf("unexpected request %s %v", r.URL, r.Header)
		}
		return transport(r)
	})
	return &Client{Session: account.Session{Store: store, HTTP: client, Now: func() time.Time { return time.Date(2026, 12, 31, 16, 1, 0, 0, time.UTC) }}}
}

func TestCanvasDeadlinesAcrossCourses(t *testing.T) {
	c := canvasFixture(t, func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query()
		switch r.URL.Path {
		case "/api/v1/courses/9":
			return servicetest.JSON(200, `{"id":9,"name":"算法"}`), nil
		case "/api/v1/courses/10":
			return servicetest.JSON(200, `{"id":10,"name":"无权限"}`), nil
		}
		if r.URL.Path != "/api/v1/users/self/profile" && q.Get("per_page") != "50" {
			t.Fatal(r.URL)
		}
		next := func(body string) *http.Response {
			resp := servicetest.JSON(200, body)
			resp.Header.Set("Link", "<"+r.URL.String()+`&page=next>; rel="next"`)
			return resp
		}
		if strings.HasSuffix(r.URL.Path, "/assignments") && q.Get("include[]") != "submission" {
			t.Fatal(r.URL)
		}
		switch r.URL.Path {
		case "/api/v1/courses":
			if q.Get("enrollment_state") != "active" || q.Get("enrollment_type") != "student" {
				t.Fatal(r.URL)
			}
			if q.Get("page") == "" {
				return next(`[{"id":8,"name":"数学"},{"id":10,"name":"无权访问"}]`), nil
			}
			return servicetest.JSON(200, `[{"id":8,"name":"数学"},{"id":9,"name":"算法"},{"id":11,"name":"未开通"}]`), nil
		case "/api/v1/courses/8/assignments":
			if q.Get("page") == "" {
				return next(`[{"id":1,"name":"最后一秒","course_id":8,"due_at":"2027-01-07T15:59:59Z","submission":{"missing":true}},
					{"id":2,"name":"刚过范围","due_at":"2027-01-07T16:00:00Z"},
					{"id":3,"name":"未设时间","due_at":null}]`), nil
			}
			return servicetest.JSON(200, `[{"id":1,"name":"重复记录","due_at":"2027-01-07T15:59:59Z"},
				{"id":4,"name":"线下","due_at":"2026-12-31T16:00:00Z","submission_types":["on_paper"],"description":"secret","html_url":"secret"}]`), nil
		case "/api/v1/courses/9/assignments":
			return servicetest.JSON(200, `[{"id":1,"name":"报告 https://example.org/a?signature=secret","due_at":"2027-01-02T10:00:00+08:00","submission":{"workflow_state":"submitted"}}]`), nil
		case "/api/v1/courses/10/assignments":
			if q.Get("page") == "" {
				return next(`[{"id":7,"name":"撤销","due_at":"2026-12-31T16:00:00Z"},{"id":8}]`), nil
			}
			return servicetest.JSON(401, `{"message":"secret"}`), nil
		case "/api/v1/users/self/profile":
			return servicetest.JSON(200, `{"id":4}`), nil
		case "/api/v1/courses/11/assignments":
			return servicetest.JSON(404, `{}`), nil
		default:
			t.Fatal(r.URL)
			return nil, nil
		}
	})
	export, summary, err := c.ExportCanvasCalendar(t.Context(), CanvasCalendarQuery{ConfirmSave: true})
	if err != nil || export.Events != 3 || !strings.Contains(summary, "结果不完整") || !strings.Contains(export.Note, "[10 11]") || !strings.Contains(export.Note, "1 项未设截止时间") {
		t.Fatal(export, summary, err)
	}
	_, file := servicetest.ReadCalendarFile(t, export)
	for _, s := range []string{"secret", "未设时间", "撤销", "重复记录", "刚过范围", "fixture-canvas", "DTEND:", "URL:", "已提交"} {
		if strings.Contains(file, s) {
			t.Fatalf("unexpected %s in calendar", s)
		}
	}
	for _, s := range []string{"最后一秒", "算法", "报告", "DTSTART:20261231T160000Z", "DTSTART:20270107T155959Z", "TRANSP:TRANSPARENT", "CLASS:PRIVATE"} {
		if !strings.Contains(file, s) {
			t.Fatalf("missing %s in calendar", s)
		}
	}
	q := CanvasDeadlinesQuery{CanvasListQuery: CanvasListQuery{Limit: 2}}
	p, text, err := c.ListCanvasDeadlines(t.Context(), q)
	if err != nil || p.Start != "2027-01-01" || p.End != "2027-01-07" || p.Total != 3 || p.Checked != 2 || p.Undated != 1 ||
		len(p.Skipped) != 2 || p.Skipped[0] != 10 || p.Skipped[1] != 11 || !strings.Contains(text, "结果不完整") || len(p.Items) != 2 || p.NextPage == nil || *p.NextPage != 2 {
		t.Fatal(p, text, err)
	}
	raw, _ := json.Marshal(p)
	if p.Items[0].ID != 4 || p.Items[0].DueAt != "2027-01-01T00:00:00+08:00" || p.Items[0].Status != "线下或无需提交" || p.Items[1].Status != "已提交" ||
		p.Items[0].URL != canvasOrigin+"/courses/8/assignments/4" || strings.Contains(text+string(raw), "secret") {
		t.Fatal(p, text)
	}
	q.Page = 2
	if p, _, err := c.ListCanvasDeadlines(t.Context(), q); err != nil || len(p.Items) != 1 || p.Items[0].Name != "最后一秒" || p.Items[0].Status != "缺交" || p.NextPage != nil {
		t.Fatal(p, err)
	}
	q.Page = 1
	q.Query = "算法"
	if p, _, err := c.ListCanvasDeadlines(t.Context(), q); err != nil || p.Total != 1 || p.Items[0].CourseID != 9 {
		t.Fatal(p, err)
	}
	q.Course = 9
	if p, _, err := c.ListCanvasDeadlines(t.Context(), q); err != nil || p.Total != 1 || p.Items[0].Name != "报告 [含参数的链接已省略]" || p.Items[0].Course != "算法" {
		t.Fatal(p, err)
	}
	q.Course = 10
	if _, _, err := c.ListCanvasDeadlines(t.Context(), q); !core.IsFailureCode(err, core.ErrDenied) {
		t.Fatal(err)
	}
	stats, text, err := c.GetCanvasAssignmentSummary(t.Context(), CanvasSummaryQuery{})
	if err != nil || stats.Checked != 2 || stats.Undated != 1 || stats.Total != 5 || stats.Due != 3 || stats.Start != "2027-01-01" || stats.End != "2027-01-07" ||
		!strings.Contains(text, "结果不完整") || !strings.Contains(text, "[10 11]") || stats.ByStatus["状态未知"] != 2 ||
		!maps.Equal(stats.DueByStatus, map[string]int{"线下或无需提交": 1, "缺交": 1, "已提交": 1}) {
		t.Fatal(stats, text, err)
	}
	raw, _ = json.Marshal(stats)
	for _, secret := range []string{"secret", "数学", "报告", "算法", "最后一秒", "未设时间", "https://"} {
		if strings.Contains(string(raw)+text, secret) {
			t.Fatal("unexpected assignment details")
		}
	}
	if _, _, err := c.GetCanvasAssignmentSummary(t.Context(), CanvasSummaryQuery{Course: new(10)}); !core.IsFailureCode(err, core.ErrDenied) {
		t.Fatal(err)
	}
}

func TestCanvasSummaryCountsOneStatusPerAssignment(t *testing.T) {
	c := canvasFixture(t, func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/api/v1/courses/8":
			return servicetest.JSON(200, `{"id":8,"name":"secret"}`), nil
		case "/api/v1/courses/8/assignments":
			return servicetest.JSON(200, `[
				{"id":1,"name":"secret","description":"secret","due_at":null,"submission":{"workflow_state":"graded","late":true,"grade":"secret","score":97}},
				{"id":2,"submission":{"workflow_state":"unsubmitted","missing":true,"excused":true}},
				{"id":3,"submission":{"workflow_state":"graded","redo_request":true}},
				{"id":4,"submission":{"workflow_state":"submitted","late":true}},
				{"id":5,"submission":{"workflow_state":"unsubmitted"}},
				{"id":6,"submission_types":["none"],"submission":{"workflow_state":"unsubmitted"}},
				{"id":7,"submission":null}]`), nil
		default:
			t.Fatalf("unexpected course %s", r.URL)
			return nil, nil
		}
	})
	p, text, err := c.GetCanvasAssignmentSummary(t.Context(), CanvasSummaryQuery{Course: new(8)})
	if err != nil || p.Checked != 1 || p.Total != 7 || p.Undated != 7 || p.Due != 0 || len(p.DueByStatus) != 0 ||
		!maps.Equal(p.ByStatus, map[string]int{"已批改": 1, "已豁免": 1, "需重交": 1, "已迟交": 1, "未提交": 1, "线下或无需提交": 1, "状态未知": 1}) {
		t.Fatal(p, text, err)
	}
	raw, _ := json.Marshal(p)
	if strings.Contains(string(raw)+text, "secret") || strings.Contains(string(raw)+text, "97") {
		t.Fatal("leaked assignment or grade")
	}
}

func TestCanvasCalendarExportsFullRangeOnlyAfterConfirmation(t *testing.T) {
	calls := 0
	c := canvasFixture(t, func(r *http.Request) (*http.Response, error) {
		calls++
		switch r.URL.Path {
		case "/api/v1/courses/9":
			return servicetest.JSON(200, `{"id":9,"name":"课程"}`), nil
		case "/api/v1/courses/9/assignments":
			if r.URL.Query().Get("page") != "" {
				return servicetest.JSON(200, `[{"id":51,"name":"期末报告","due_at":"2027-01-01T13:00:00+08:00"}]`), nil
			}
			var rows []string
			for i := 1; i <= 50; i++ {
				rows = append(rows, fmt.Sprintf(`{"id":%d,"name":"常规作业","due_at":"2027-01-01T11:00:00+08:00"}`, i))
			}
			resp := servicetest.JSON(200, "["+strings.Join(rows, ",")+"]")
			resp.Header.Set("Link", "<"+r.URL.String()+`&page=2>; rel="next"`)
			return resp, nil
		default:
			t.Fatal(r.URL)
			return nil, nil
		}
	})
	q := CanvasCalendarQuery{Course: 9, Start: "2027-01-01", Days: 1}
	if _, _, err := c.ExportCanvasCalendar(t.Context(), q); !core.IsFailureCode(err, core.ErrUsage) || calls != 0 {
		t.Fatal(err, calls)
	}
	q.ConfirmSave = true
	p, _, err := c.ExportCanvasCalendar(t.Context(), q)
	if err != nil || p.Events != 51 || calls != 3 {
		t.Fatal(p, err, calls)
	}
	q.Query = "期末"
	single, _, err := c.ExportCanvasCalendar(t.Context(), q)
	if err != nil || single.Events != 1 || single.Path == p.Path {
		t.Fatal(single, err)
	}
	cal, _ := servicetest.ReadCalendarFile(t, single)
	if cal.Events()[0].Id() != "canvas-9-51@sjtu-mcp.local" {
		t.Fatal(cal.Events()[0].Id())
	}
	q.Start = "2027-01-02"
	if p, _, err := c.ExportCanvasCalendar(t.Context(), q); !core.IsFailureCode(err, core.ErrNotFound) || p != nil {
		t.Fatal(p, err)
	}
}

func TestCanvasDeadlineAccountAndPageIsolation(t *testing.T) {
	q := CanvasDeadlinesQuery{CanvasListQuery: CanvasListQuery{Course: 8}}
	var c *Client
	changeAccount := func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/api/v1/courses/8" {
			return servicetest.JSON(200, `{"id":8,"name":"数学"}`), nil
		}
		if r.URL.Path != "/api/v1/courses/8/assignments" {
			t.Fatal(r.URL)
		}
		if err := c.Store.SaveToken(t.Context(), core.ServiceCanvas, "another-account"); err != nil {
			t.Fatal(err)
		}
		return servicetest.JSON(200, `[{"id":1,"name":"secret","due_at":"2027-01-01T02:00:00Z"}]`), nil
	}
	c = canvasFixture(t, changeAccount)
	if p, text, err := c.GetCanvasAssignmentSummary(t.Context(), CanvasSummaryQuery{Course: new(8)}); !core.IsFailureCode(err, core.ErrChanged) || p != nil || text != "" {
		t.Fatal(p, text, err)
	}
	c = canvasFixture(t, changeAccount)
	if p, text, err := c.ListCanvasDeadlines(t.Context(), q); !core.IsFailureCode(err, core.ErrChanged) || p != nil || text != "" {
		t.Fatal(p, text, err)
	}
	c = canvasFixture(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/api/v1/courses/8" {
			return servicetest.JSON(200, `{"id":8,"name":"数学"}`), nil
		}
		if r.URL.Path != "/api/v1/courses/8/assignments" {
			t.Fatal(r.URL)
		}
		resp := servicetest.JSON(200, `[]`)
		resp.Header.Set("Link", `</api/v1/courses/9/assignments?page=2>; rel="next"`)
		return resp, nil
	})
	if _, _, err := c.ListCanvasDeadlines(t.Context(), q); !core.IsFailureCode(err, core.ErrResponse) {
		t.Fatal(err)
	}
	c = canvasFixture(t, func(r *http.Request) (*http.Response, error) { return servicetest.JSON(401, `{}`), nil })
	if _, _, err := c.ListCanvasDeadlines(t.Context(), q); !core.IsFailureCode(err, core.ErrExpired) {
		t.Fatal(err)
	}
}

func TestCanvasMissingAssignments(t *testing.T) {
	c := canvasFixture(t, func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query()
		if r.URL.Path != "/api/v1/users/self/missing_submissions" || q.Get("course_ids[]") != "8" || q.Get("filter[]") != "submittable" || q.Get("include[]") != "course" {
			t.Fatal(r.URL)
		}
		return servicetest.JSON(200, `[{"id":99,"course_id":8,"course":{"name":"数学"},"name":"报告","description":"secret","due_at":"2026-12-02T23:59:59Z","html_url":"secret"}]`), nil
	})
	m, text, err := c.ListCanvasMissing(t.Context(), CanvasMissingQuery{CanvasListQuery: CanvasListQuery{Course: 8, Query: "数学"}, Submittable: true})
	if err != nil || len(m.Items) != 1 || m.Items[0].Status != "缺交" || m.Items[0].DueAt != "2026-12-03T07:59:59+08:00" || strings.Contains(text, "secret") || !strings.Contains(text, "/assignments/99") {
		t.Fatal(m, text, err)
	}
}

func TestCanvasDeadlinesBadInputAndResponses(t *testing.T) {
	body := ""
	c := canvasFixture(t, func(r *http.Request) (*http.Response, error) {
		if body == "" {
			t.Fatal("invalid query made request")
		}
		if r.URL.Path == "/api/v1/courses/8" {
			return servicetest.JSON(200, `{"id":8,"name":"数学"}`), nil
		}
		return servicetest.JSON(200, body), nil
	})
	for _, q := range []CanvasDeadlinesQuery{{Days: 91}, {Start: "2026-02-29"}, {Start: "2026-01-01&observed_user_id=9"}, {CanvasListQuery: CanvasListQuery{Course: -1}}, {CanvasListQuery: CanvasListQuery{Limit: 51}}} {
		if _, _, err := c.ListCanvasDeadlines(t.Context(), q); !core.IsFailureCode(err, core.ErrUsage) {
			t.Fatal(q, err)
		}
	}
	for _, body = range []string{`null`, `{}`, `[{"id":1,"course_id":7,"name":"其他课程"}]`,
		`[{"id":1,"course_id":8,"name":"异常日期","due_at":"yesterday"}]`} {
		if _, _, err := c.ListCanvasDeadlines(t.Context(), CanvasDeadlinesQuery{CanvasListQuery: CanvasListQuery{Course: 8}}); !core.IsFailureCode(err, core.ErrResponse) {
			t.Fatal(body, err)
		}
		if _, _, err := c.ListCanvasMissing(t.Context(), CanvasMissingQuery{CanvasListQuery: CanvasListQuery{Course: 8}}); !core.IsFailureCode(err, core.ErrResponse) {
			t.Fatal(body, err)
		}
	}
}
