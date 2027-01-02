package jcourse

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
)

func TestGetJCourseTeacherAndValidation(t *testing.T) {
	calls := 0
	body := `{"id":17,"name":"张\u202e三\u001b[31m","department":"电子信息与\n电气工程学院","title":"副\t教授"}`
	c := jcourseFixture(t, func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Path != "/api/teacher/17" || len(r.URL.Query()) != 0 {
			t.Fatalf("unexpected request: %s", r.URL.String())
		}
		return servicetest.JSON(200, body), nil
	})

	teacher, text, err := c.GetJCourseTeacher(t.Context(), JCourseTeacherQuery{Teacher: 17})
	if err != nil {
		t.Fatal(err)
	}
	if teacher.ID != 17 || teacher.Name != "张三" || teacher.Department != "电子信息与 电气工程学院" || teacher.Title != "副教授" {
		t.Fatalf("unexpected teacher: %+v", teacher)
	}
	if text != "17  张三  电子信息与 电气工程学院  副教授" {
		t.Fatalf("unexpected text: %q", text)
	}
	if strings.Contains(text, "\x1b") || strings.ContainsRune(text, '\u202e') {
		t.Fatalf("control chars leaked: %q", text)
	}

	// Invalid query ID must fail before making any HTTP call.
	prevCalls := calls
	for _, id := range []int{0, -1} {
		if got, gotText, err := c.GetJCourseTeacher(t.Context(), JCourseTeacherQuery{Teacher: id}); !core.IsFailureCode(err, core.ErrUsage) || got != nil || gotText != "" || calls != prevCalls {
			t.Fatalf("id=%d: got=%v text=%q err=%v calls=%d", id, got, gotText, err, calls)
		}
	}

	// Mismatched ID, empty name, or malformed JSON must return ErrResponse.
	for _, bad := range []string{
		`{"id":18,"name":"张三"}`,
		`{"id":17,"name":"  \u001b[31m\u202e  "}`,
		`{}`,
		`[]`,
	} {
		body = bad
		if got, gotText, err := c.GetJCourseTeacher(t.Context(), JCourseTeacherQuery{Teacher: 17}); !core.IsFailureCode(err, core.ErrResponse) || got != nil || gotText != "" {
			t.Fatalf("bad=%s: got=%v text=%q err=%v", bad, got, gotText, err)
		}
	}
}

func TestListJCourseAnnouncementsFormatsAndSanitization(t *testing.T) {
	body := `[]`
	c := jcourseFixture(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/api/announcement/" || len(r.URL.Query()) != 0 {
			t.Fatalf("unexpected request: %s", r.URL.String())
		}
		return servicetest.JSON(200, body), nil
	})

	// Empty array
	res, text, err := c.ListJCourseAnnouncements(t.Context())
	if err != nil || len(res.Items) != 0 || res.Items == nil || text != "选课社区暂无公告。" {
		t.Fatalf("empty array: res=%+v text=%q err=%v", res, text, err)
	}

	// Array format with control char stripping and message fallback
	body = `[
		{"id":1,"title":"系统\n维护\u001b[31m\u202e","content":"今晚 23:00\r\n暂停服务\u0007","created_at":"2026-01-10T04:00:00Z"},
		{"id":2,"title":"备用字段公告","content":"   ","message":"来自 message 的正文"}
	]`
	res, text, err = c.ListJCourseAnnouncements(t.Context())
	if err != nil || len(res.Items) != 2 {
		t.Fatalf("array: res=%+v text=%q err=%v", res, text, err)
	}
	if res.Items[0].Title != "系统 维护" || res.Items[0].Content != "今晚 23:00\n暂停服务" || res.Items[0].CreatedAt != "2026-01-10T04:00:00Z" {
		t.Fatalf("sanitization failed: %+v", res.Items[0])
	}
	if res.Items[1].Content != "来自 message 的正文" {
		t.Fatalf("message fallback failed: %+v", res.Items[1])
	}
	if !strings.Contains(text, "[公告 1]  系统 维护  2026/01/10 12:00\n今晚 23:00\n暂停服务") ||
		!strings.Contains(text, "[公告 2]  备用字段公告\n来自 message 的正文") {
		t.Fatalf("unexpected formatted text: %q", text)
	}
	raw, _ := json.Marshal(res)
	if strings.Contains(string(raw)+text, "\x1b") || strings.ContainsRune(string(raw)+text, '\u202e') || strings.ContainsRune(string(raw)+text, '\x07') {
		t.Fatalf("control chars leaked: %s %q", string(raw), text)
	}

	// Paginated {"results": [...]} format
	body = `{"results":[{"id":3,"title":"新学期通知","content":"` + strings.Repeat("字", 4005) + `"}]}`
	res, text, err = c.ListJCourseAnnouncements(t.Context())
	if err != nil || len(res.Items) != 1 || res.Items[0].ID != 3 || len([]rune(res.Items[0].Content)) != 4001 || !strings.Contains(text, "[公告 3]  新学期通知") {
		t.Fatalf("results format: res=%+v text=%q err=%v", res, text, err)
	}

	// Empty paginated results
	body = `{"results":[]}`
	res, text, err = c.ListJCourseAnnouncements(t.Context())
	if err != nil || len(res.Items) != 0 || res.Items == nil || text != "选课社区暂无公告。" {
		t.Fatalf("empty results: res=%+v text=%q err=%v", res, text, err)
	}

	// Invalid payloads and illegal items must return ErrResponse
	for _, bad := range []string{
		`null`,
		`{}`,
		`{"results":null}`,
		`[{"id":0,"title":"无效编号","content":"内容"}]`,
		`[{"id":5,"title":"   ","content":"\u001b[31m","message":""}]`,
	} {
		body = bad
		if got, gotText, err := c.ListJCourseAnnouncements(t.Context()); !core.IsFailureCode(err, core.ErrResponse) || got != nil || gotText != "" {
			t.Fatalf("bad=%s: got=%v text=%q err=%v", bad, got, gotText, err)
		}
	}
}
