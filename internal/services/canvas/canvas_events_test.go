package canvas

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
)

func TestCanvasEvents(t *testing.T) {
	body := `[{"id":1,"context_code":"course_8","title":"答疑","start_at":"2026-12-31T16:00:00Z","location_name":"东上院","description":"secret"},
 {"id":2,"context_code":"course_8","all_day":true,"all_day_date":"2027-01-01","title":"答疑 https://example.org/?key=secret"},
 {"id":3,"context_code":"course_8","title":"答疑","start_at":"2027-01-01T16:00:00Z"},
 {"id":4,"context_code":"course_8","workflow_state":"deleted"}]`
	c := canvasFixture(t, func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query()
		if r.URL.Path != "/api/v1/calendar_events" || q.Get("type") != "event" || q.Get("context_codes[]") != "course_8" || q.Get("start_date") != "2026-12-31T16:00:00Z" || q.Get("end_date") != "2027-01-01T16:00:00Z" || q.Has("query") {
			t.Fatal(r.URL)
		}
		return servicetest.JSON(200, body), nil
	})
	q := CanvasEventsQuery{CanvasCourseQuery: CanvasCourseQuery{Course: 8, Query: "答疑", Limit: 1}, Days: 1}
	p, _, err := c.ListCanvasEvents(t.Context(), q)
	if err != nil || len(p.Items) != 1 || p.Items[0].Start != "2027-01-01T00:00:00+08:00" || p.NextPage == nil {
		t.Fatal(p, err)
	}
	q.Page = 2
	p, text, err := c.ListCanvasEvents(t.Context(), q)
	raw, _ := json.Marshal(p)
	if err != nil || len(p.Items) != 1 || p.NextPage != nil || !strings.Contains(text, "全天") || strings.Contains(text+string(raw), "secret") {
		t.Fatal(p, text, err)
	}
	body = strings.ReplaceAll(body, "course_8", "course_9")
	if _, _, err := c.ListCanvasEvents(t.Context(), q); !core.IsFailureCode(err, core.ErrResponse) {
		t.Fatal(err)
	}
	q.Days = 91
	if _, _, err := c.ListCanvasEvents(t.Context(), q); !core.IsFailureCode(err, core.ErrUsage) {
		t.Fatal(err)
	}
}

func TestCanvasEventsSections(t *testing.T) {
	body := `[{"id":1,"context_code":"course_8","title":"全班讲座","start_at":"2027-01-01T01:00:00Z"},
 {"id":2,"context_code":"course_8","hidden":true,"title":"隐藏的总安排","start_at":"2027-01-01T02:00:00Z"},
 {"id":3,"context_code":"course_section_17","effective_context_code":"course_8","title":"分班答疑","start_at":"2027-01-01T03:00:00Z"},
 {"id":4,"context_code":"user_7","effective_context_code":"course_8","appointment_group_id":42,"title":"个人预约","start_at":"2027-01-01T04:00:00Z"}]`
	c := canvasFixture(t, func(*http.Request) (*http.Response, error) { return servicetest.JSON(200, body), nil })
	q := CanvasEventsQuery{CanvasCourseQuery: CanvasCourseQuery{Course: 8, Limit: 2}}
	p, text, err := c.ListCanvasEvents(t.Context(), q)
	if err != nil || len(p.Items) != 2 || p.Items[0].ID != 1 || p.Items[1].ID != 3 || p.NextPage != nil ||
		!strings.Contains(text, "分班答疑") || strings.Contains(text, "隐藏的总安排") || strings.Contains(text, "个人预约") {
		t.Fatal(p, text, err)
	}
	for _, fields := range []string{
		`"context_code":"course_section_17"`,
		`"context_code":"course_section_17","effective_context_code":"course_9"`,
		`"context_code":"course_section_x","effective_context_code":"course_8"`,
		`"context_code":"course_9","effective_context_code":"course_8"`,
		`"context_code":"course_8","effective_context_code":"course_9"`,
		`"context_code":"user_7","effective_context_code":"course_8"`,
	} {
		body = `[{"id":5,"title":"其他事件","start_at":"2027-01-01T01:00:00Z",` + fields + `}]`
		if p, text, err := c.ListCanvasEvents(t.Context(), q); !core.IsFailureCode(err, core.ErrResponse) || len(p.Items) != 0 || text != "" {
			t.Fatalf("%s: %+v %q %v", fields, p, text, err)
		}
	}
}
