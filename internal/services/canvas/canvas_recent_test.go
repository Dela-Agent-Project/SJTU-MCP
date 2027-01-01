package canvas

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
)

func TestCanvasRecentAnnouncementsWindowAndBatchAccess(t *testing.T) {
	const courses = `[{"id":8,"name":"算法"},{"id":8,"name":"重复"},{"id":9,"course_code":"CS"},{"id":10,"name":"无权限"}]`
	const first = `[{"id":4,"context_code":"course_8","title":"AI 复习 https://s.invalid/?key=secret-marker","posted_at":"2026-12-30T16:00:00Z","author":{"name":"secret-marker"},"message":"secret-marker"},
	{"id":5,"context_code":"course_8","title":"AI 不在查询范围","posted_at":"2026-12-30T15:59:59Z"},
	{"id":6,"context_code":"course_8","title":"AI 草稿","posted_at":"2026-12-31T15:01:00Z","published":false},
	{"id":7,"context_code":"course_8","title":"AI 延迟公告","posted_at":"2026-12-31T15:01:00Z","delayed_post_at":"2027-01-01T15:01:00Z"},
	{"id":8,"context_code":"course_8","title":"AI 未来","posted_at":"2026-12-31T16:01:01Z"}]`
	const last = `[{"id":4,"context_code":"course_8","title":"AI 重复","posted_at":"2026-12-30T16:00:00Z"},{"id":9,"context_code":"course_8","title":"考试","posted_at":"2026-12-31T10:00:00Z"}]`
	received := 0
	c := canvasFixture(t, func(r *http.Request) (*http.Response, error) {
		received++
		q := r.URL.Query()
		switch r.URL.Path {
		case "/api/v1/users/self/profile":
			return servicetest.JSON(200, `{"id":123}`), nil
		case "/api/v1/courses":
			if q.Get("enrollment_type") != "student" || q.Get("enrollment_state") != "active" {
				t.Fatal(r.URL)
			}
			return servicetest.JSON(200, courses), nil
		case "/api/v1/announcements":
			if q.Get("active_only") != "true" || q.Get("start_date") != "2026-12-30T16:00:00Z" || q.Get("end_date") != "2026-12-31T16:01:00Z" || q.Get("per_page") != "50" || q.Has("query") {
				t.Fatal(r.URL)
			}
			next := func(body string) *http.Response {
				resp := servicetest.JSON(200, body)
				resp.Header.Set("Link", "<"+r.URL.String()+`&page=2>; rel="next"`)
				return resp
			}
			switch strings.Join(q["context_codes[]"], ",") {
			case "course_8,course_9,course_10":
				if q.Get("page") == "" {
					return next(`[{"id":10,"context_code":"course_8","title":"secret-marker","posted_at":"2026-12-31T10:00:00Z"}]`), nil
				}
				return servicetest.JSON(403, `{}`), nil
			case "course_8":
				if q.Get("page") == "" {
					return next(first), nil
				}
				return servicetest.JSON(200, last), nil
			case "course_9":
				return servicetest.JSON(200, `[{"id":4,"context_code":"course_9","title":"AI 最新","posted_at":"2026-12-31T16:01:00Z","attachments":["secret-marker"]}]`), nil
			case "course_10":
				return servicetest.JSON(404, `{}`), nil
			}
		}
		t.Fatal(r.URL)
		return nil, nil
	})
	for _, q := range []CanvasRecentQuery{{Days: new(0)}, {Days: new(31)}, {Limit: 51}, {Page: -1}, {Query: " "}} {
		if _, _, err := c.ListCanvasRecentAnnouncements(t.Context(), q); !core.IsFailureCode(err, core.ErrUsage) || received != 0 {
			t.Fatal(q, err, received)
		}
	}
	q := CanvasRecentQuery{Days: new(2), Query: "ＡＩ", Limit: 1}
	p, text, err := c.ListCanvasRecentAnnouncements(t.Context(), q)
	if err != nil || p.Checked != 2 || p.Total != 2 || len(p.Items) != 1 || p.NextPage == nil || *p.NextPage != 2 || p.Start != "2026-12-31" || p.End != "2027-01-01" || p.Items[0].Course != "CS" || p.Items[0].PostedAt != "2027-01-01T00:01:00+08:00" || len(p.Skipped) != 1 || p.Skipped[0] != 10 || !strings.Contains(text, "结果不完整") || !strings.Contains(text, "[10]") {
		t.Fatal(p, text, err)
	}
	q.Page = 2
	p, text, err = c.ListCanvasRecentAnnouncements(t.Context(), q)
	if err != nil || len(p.Items) != 1 || p.Items[0].CourseID != 8 || p.NextPage != nil || !strings.Contains(text, "/courses/8/discussion_topics/4") {
		t.Fatal(p, text, err)
	}
	p, text, err = c.ListCanvasRecentAnnouncements(t.Context(), CanvasRecentQuery{Days: new(2)})
	raw, _ := json.Marshal(p)
	if err != nil || p.Total != 3 || len(p.Items) != 3 || p.Items[1].Title != "考试" || strings.Contains(text+string(raw), "secret-marker") {
		t.Fatal(p, text, err)
	}
}

func TestCanvasRecentAnnouncementsScopeAndBatchSize(t *testing.T) {
	ids := make([]string, 21)
	for i := range ids {
		ids[i] = fmt.Sprintf(`{"id":%d}`, i+1)
	}
	calls := 0
	status := 200
	profileStatus := 200
	body := "[]"
	c := canvasFixture(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/api/v1/courses" {
			return servicetest.JSON(200, "["+strings.Join(ids, ",")+"]"), nil
		}
		if r.URL.Path == "/api/v1/users/self/profile" {
			return servicetest.JSON(profileStatus, `{}`), nil
		}
		calls++
		if r.URL.Path != "/api/v1/announcements" || len(r.URL.Query()["context_codes[]"]) > 20 {
			t.Fatal(r.URL)
		}
		return servicetest.JSON(status, body), nil
	})
	p, _, err := c.ListCanvasRecentAnnouncements(t.Context(), CanvasRecentQuery{})
	if err != nil || calls != 2 || p.Checked != 21 || p.Start != "2026-12-26" || p.Total != 0 {
		t.Fatal(p, err, calls)
	}
	body = `[{"id":3,"context_code":"user_123","posted_at":"2026-12-31T16:00:00Z","title":"secret-marker"}]`
	if p, text, err := c.ListCanvasRecentAnnouncements(t.Context(), CanvasRecentQuery{}); !core.IsFailureCode(err, core.ErrResponse) || p != nil || text != "" {
		t.Fatal(p, text, err)
	}
	status, calls = 429, 0
	if _, _, err := c.ListCanvasRecentAnnouncements(t.Context(), CanvasRecentQuery{}); !core.IsFailureCode(err, core.ErrRateLimit) || calls != 1 {
		t.Fatal(err, calls)
	}
	for _, denied := range []int{403, 404} {
		status, calls, profileStatus = 403, 0, denied
		if p, _, err := c.ListCanvasRecentAnnouncements(t.Context(), CanvasRecentQuery{}); !core.IsFailureCode(err, core.ErrResponse) || calls != 1 || p != nil {
			t.Fatal(p, err, calls)
		}
	}
}
