package mcpserver

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
)

func testClient(t *testing.T, svc *services.Client) *mcp.ClientSession {
	t.Helper()
	ctx := t.Context()
	st, ct := mcp.NewInMemoryTransports()
	srv := NewServer(svc, nil)
	serverSess, err := srv.Connect(ctx, st, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	t.Cleanup(func() { serverSess.Close() })

	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	clientSess, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { clientSess.Close() })
	return clientSess
}

type testTransport func(*http.Request) (*http.Response, error)

func (f testTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestPublicDiningComparison(t *testing.T) {
	client := testClient(t, &services.Client{HTTP: &http.Client{Transport: testTransport(func(req *http.Request) (*http.Response, error) {
		var body string
		switch req.URL.String() {
		case "https://campuslife.sjtu.edu.cn/api/jczs/main":
			body = `{"code":0,"data":[{"id":200,"name":"二餐","campus":"闵行","isOpen":1},{"id":700,"name":"七餐","campus":"闵行","isOpen":1}]}`
		case "https://campuslife.sjtu.edu.cn/api/jczs/sub?id=200", "https://campuslife.sjtu.edu.cn/api/jczs/sub?id=700":
			body = `{"code":0,"data":{"scheduleStatus":0,"subs":[{"name":"一楼","isOpen":1}]}}`
		default:
			t.Errorf("unexpected URL: %s", req.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}})
	res, err := client.CallTool(t.Context(), &mcp.CallToolParams{Name: "compare_sjtu_dining_indices", Arguments: map[string]any{"ids": []int{700, 200}}})
	if err != nil || res.IsError || res.StructuredContent == nil || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, "不足以比较") {
		t.Fatal(res, err)
	}
}

func TestPublicNewsTool(t *testing.T) {
	client := testClient(t, &services.Client{HTTP: &http.Client{Transport: testTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != "https://news.sjtu.edu.cn/zhxw/index.html" {
			t.Errorf("unexpected URL: %s", req.URL)
		}
		body := `<a href="/zhxw/20261001/12.html"><p class="dot">新学期</p></a>`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}})
	res, err := client.CallTool(t.Context(), &mcp.CallToolParams{Name: "list_sjtu_news", Arguments: map[string]any{"query": "学期"}})
	if err != nil || res.IsError || res.StructuredContent == nil || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, "zhxw/20261001/12") {
		t.Fatalf("news: %+v err=%v", res, err)
	}
}

func TestStudyRoomsTool(t *testing.T) {
	client := testClient(t, &services.Client{HTTP: &http.Client{Transport: testTransport(func(req *http.Request) (*http.Response, error) {
		body := `{"code":200,"data":{"freeClassRoomList":"[{\"name\":\"上院201\",\"buildName\":\"上院\",\"classRoomType\":\"自修教室\",\"seatNum\":\"62\",\"realTimeNum\":0}]"}}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}})
	res, err := client.CallTool(t.Context(), &mcp.CallToolParams{Name: "list_sjtu_study_rooms", Arguments: map[string]any{"building": "上院"}})
	if err != nil || res.IsError || res.StructuredContent == nil || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, "上院201") {
		t.Fatalf("study rooms: %+v err=%v", res, err)
	}
}

// testClient does not advertise elicitation. Only the remote site and OS
// keyring are simulated, so an extra form would break either write here.
func TestShareWithoutClientPrompts(t *testing.T) {
	ctx := t.Context()
	store := &core.Store{HomeDir: t.TempDir(), Keyring: &teachingKeyring{}}
	if err := store.SaveToken(ctx, core.ServiceShare, "fixture"); err != nil {
		t.Fatal(err)
	}
	const pdf = "%PDF-1.7\nfixture\n%%EOF"
	const storage = "https://s3.jcloud.sjtu.edu.cn/example?temporary-link"
	purchases := 0
	svc := services.NewClient(store)
	svc.HTTP = &http.Client{Transport: testTransport(func(req *http.Request) (*http.Response, error) {
		var data string
		switch req.URL.Path {
		case "/api/v1/material/get/15":
			data = fmt.Sprintf(`{"id":15,"name":"期末卷","like_count":5,"hate_count":2,"comment_count":1,"file_name":"sample.pdf","size":%d,"points":2,"is_mine":false,"has_purchased":%t}`, len(pdf), purchases > 0)
		case "/api/v1/material/get/15/comments":
			data = `{"count":1,"records":[{"id":40,"material_id":15,"content":"附参考解答"}]}`
		case "/api/v1/material/purchase/15":
			purchases++
			data = "null"
		case "/api/v1/material/download/15":
			data = fmt.Sprintf("%q", storage)
		case "/example":
			if req.Header.Get("Auth") != "" || req.URL.String() != storage {
				t.Error("unexpected storage request")
			}
			return &http.Response{StatusCode: 200, ContentLength: int64(len(pdf)), Body: io.NopCloser(strings.NewReader(pdf))}, nil
		default:
			t.Errorf("unexpected request to %s", req.URL.Path)
			return nil, fmt.Errorf("unexpected route")
		}
		body := `{"code":200,"success":true,"data":` + data + `}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	client := testClient(t, svc)
	call := func(name string, args map[string]any, want string) {
		t.Helper()
		res, err := client.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil || res.IsError || res.StructuredContent == nil || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, want) {
			t.Fatalf("%s: %+v err=%v", name, res, err)
		}
	}
	call("get_sjtu_share_material_feedback", map[string]any{"id": 15}, "附参考解答")
	if purchases != 0 {
		t.Fatal("reading comments must not buy the material")
	}
	call("purchase_sjtu_share_material", map[string]any{"id": 15}, "2 积分")
	path := filepath.Join(t.TempDir(), "复习 资料", "期末卷.pdf")
	call("download_sjtu_share_material", map[string]any{"id": 15, "output": path}, path)
	if data, err := os.ReadFile(path); err != nil || string(data) != pdf || purchases != 1 {
		t.Fatal("requested path or purchase count incorrect", err, purchases)
	}
}

func TestMCPServerRegistersCampusToolsAndEnforcesSignedOut(t *testing.T) {
	ctx := t.Context()
	clientSess := testClient(t, services.NewClient(&core.Store{HomeDir: t.TempDir()}))
	listed, err := clientSess.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(listed.Tools) != 121 {
		t.Fatalf("expected 121 MCP tools, got %d", len(listed.Tools))
	}
	for _, tool := range listed.Tools {
		purchase := tool.Name == "purchase_sjtu_share_material"
		wantReadOnly := !purchase && tool.Name != "download_sjtu_share_material" && tool.Name != "download_sjtu_mail_attachment" && tool.Name != "download_plan" && tool.Name != "read_canvas_page" && tool.Name != "download_canvas_file" && tool.Name != "export_sjtu_timetable_calendar" && tool.Name != "export_sjtu_exam_calendar" && tool.Name != "export_canvas_deadline_calendar"
		if tool.Annotations == nil || tool.Annotations.ReadOnlyHint != wantReadOnly {
			t.Fatalf("tool %s readOnlyHint mismatch: %+v", tool.Name, tool.Annotations)
		}
		if tool.Annotations.DestructiveHint == nil || *tool.Annotations.DestructiveHint != purchase {
			t.Fatalf("tool %s destructiveHint should be %v", tool.Name, purchase)
		}
	}

	// Directory search works without login.
	dirRes, err := clientSess.CallTool(ctx, &mcp.CallToolParams{
		Name:      "search_sjtu_services",
		Arguments: map[string]any{"query": "邮箱"},
	})
	if err != nil || dirRes.IsError {
		t.Fatalf("search_sjtu_services failed: %+v err=%v", dirRes, err)
	}
	if tc, ok := dirRes.Content[0].(*mcp.TextContent); !ok || !strings.Contains(tc.Text, "mail.sjtu.edu.cn") {
		t.Fatalf("unexpected directory content: %+v", dirRes.Content)
	}

	periods, err := clientSess.CallTool(ctx, &mcp.CallToolParams{Name: "get_sjtu_class_times", Arguments: map[string]any{}})
	if err != nil || periods.IsError || !strings.Contains(periods.Content[0].(*mcp.TextContent).Text, "18:00–20:20") {
		t.Fatalf("class times: %+v %v", periods, err)
	}

	calendar, err := clientSess.CallTool(ctx, &mcp.CallToolParams{Name: "get_sjtu_academic_calendar", Arguments: map[string]any{"year": "2026-2027"}})
	if err != nil || calendar.IsError || !strings.Contains(calendar.Content[0].(*mcp.TextContent).Text, "第 12 周周一") {
		t.Fatalf("academic calendar: %+v %v", calendar, err)
	}
	week, err := clientSess.CallTool(ctx, &mcp.CallToolParams{Name: "get_sjtu_teaching_week", Arguments: map[string]any{"date": "2026-09-20"}})
	if err != nil || week.IsError || !strings.Contains(week.Content[0].(*mcp.TextContent).Text, "第 3 周周五") {
		t.Fatalf("teaching week: %+v %v", week, err)
	}

	notes, err := clientSess.CallTool(ctx, &mcp.CallToolParams{Name: "search_sjtu_course_notes", Arguments: map[string]any{"query": "高数", "category": "math"}})
	if err != nil || notes.IsError || !strings.Contains(notes.Content[0].(*mcp.TextContent).Text, "MATH1201") {
		t.Fatalf("course notes: %+v %v", notes, err)
	}

	// Protected tools fail cleanly with login instructions when signed out.
	for _, call := range []struct {
		name string
		args map[string]any
		want string
	}{
		{"get_sjtu_timetable", map[string]any{}, "login"},
		{"get_sjtu_timetable", map[string]any{"graduate": true, "date": "today"}, "login"},
		{"list_sjtu_free_periods", map[string]any{"graduate": true}, "login"},
		{"export_sjtu_timetable_calendar", map[string]any{"graduate": true, "week": "all", "confirmSave": true}, "login"},
		{"export_sjtu_timetable_calendar", map[string]any{"week": "all", "confirmSave": false}, "明文"},
		{"export_sjtu_exam_calendar", map[string]any{"confirmSave": false}, "明文"},
		{"export_sjtu_exam_calendar", map[string]any{"semester": "", "confirmSave": true}, "参数无效"},
		{"export_sjtu_exam_calendar", map[string]any{"semester": "2026-2027-1", "confirmSave": true}, "login"},
		{"export_sjtu_timetable_calendar", map[string]any{"week": 2, "confirmSave": true}, "login"},
		{"export_sjtu_timetable_calendar", map[string]any{"week": 2, "semester": "", "confirmSave": true}, "参数无效"},
		{"export_canvas_deadline_calendar", map[string]any{"confirmSave": false}, "明文"},
		{"export_canvas_deadline_calendar", map[string]any{"course": 0, "confirmSave": true}, "参数无效"},
		{"export_canvas_deadline_calendar", map[string]any{"query": "", "confirmSave": true}, "参数无效"},
		{"export_canvas_deadline_calendar", map[string]any{"days": 0, "confirmSave": true}, "参数无效"},
		{"export_canvas_deadline_calendar", map[string]any{"start": "", "confirmSave": true}, "参数无效"},
		{"export_canvas_deadline_calendar", map[string]any{"days": 14, "confirmSave": true}, "login canvas"},
		{"list_sjtu_free_periods", map[string]any{"date": "tomorrow"}, "login"},
		{"search_sjtu_graduate_forms", map[string]any{"page": 0}, "参数无效"},
		{"search_sjtu_graduate_forms", map[string]any{"category": "work"}, "参数无效"},
		{"search_sjtu_templates", map[string]any{"category": "external"}, "参数无效"},
		{"search_sjtu_templates", map[string]any{"page": 0}, "参数无效"},
		{"search_sjtu_course_notes", map[string]any{"page": 0}, "参数无效"},
		{"search_sjtu_course_notes", map[string]any{"category": "wrong"}, "参数无效"},
		{"list_sjtu_career_events", map[string]any{"kind": "other"}, "参数无效"},
		{"list_sjtu_career_events", map[string]any{"page": 0}, "参数无效"},
		{"list_sjtu_curricula", map[string]any{"cohort": "202x"}, "参数无效"},
		{"list_sjtu_curricula", map[string]any{"page": 0}, "参数无效"},
		{"list_sjtu_minors", map[string]any{"cohort": "all"}, "参数无效"},
		{"search_sjtu_dining_guide", map[string]any{"campus": "校区"}, "参数无效"},
		{"get_sjtu_bus_routes", map[string]any{"from": "包图", "to": "包玉刚图书馆"}, "参数无效"},
		{"compare_sjtu_dining_indices", map[string]any{"ids": []int{200, 200}}, "参数无效"},
		{"list_sjtu_recent_notices", map[string]any{"days": 0}, "参数无效"},
		{"list_sjtu_recent_notices", map[string]any{"days": 91}, "参数无效"},
		{"search_sjtu_logistics_notices", map[string]any{"page": 0}, "参数无效"},
		{"search_sjtu_logistics_notices", map[string]any{"before": "2026-02-29"}, "参数无效"},
		{"get_sjtu_minor_curriculum", map[string]any{"cohort": "2025", "code": "../me"}, "参数无效"},
		{"get_sjtu_curriculum", map[string]any{"id": "../me"}, "参数无效"},
		{"list_sjtu_curriculum_courses", map[string]any{"id": "4E34A4CBEA26FFC1E065F8163EE1DCCC", "scope": "registered"}, "参数无效"},
		{"list_sjtu_curriculum_courses", map[string]any{"id": "4E34A4CBEA26FFC1E065F8163EE1DCCC", "page": 0}, "参数无效"},
		{"search_sjtu_job_postings", map[string]any{"kind": "talk"}, "参数无效"},
		{"search_sjtu_job_postings", map[string]any{"page": 0}, "参数无效"},
		{"get_sjtu_job_posting", map[string]any{"id": "../x"}, "参数无效"},
		{"get_sjtu_job_posting", map[string]any{"id": "123", "page": 0}, "参数无效"},
		{"grades", map[string]any{}, "login"},
		{"study_progress", map[string]any{}, "login"},
		{"download_plan", map[string]any{"cohort": "2024", "programId": "plan"}, "login"},
		{"list_sjtu_activity_types", map[string]any{}, "login activity"},
		{"list_sjtu_activities", map[string]any{"available": true}, "login activity"},
		{"list_sjtu_activities", map[string]any{"page": 0}, "参数无效"},
		{"get_sjtu_activity", map[string]any{"id": 2}, "login activity"},
		{"search_sjtu_share_courses", map[string]any{"query": "高等数学"}, "login share"},
		{"list_canvas_videos", map[string]any{"course": 93095}, "login canvas"},
		{"list_canvas_videos", map[string]any{"course": 93095, "date": "2026-99-99"}, "参数无效"},
		{"get_canvas_video_subtitles", map[string]any{"course": 93095, "recording": 1}, "login canvas"},
		{"get_canvas_video_subtitles", map[string]any{"course": 93095, "recording": 1, "startSec": 60, "endSec": 10}, "参数无效"},
		{"get_canvas_video_summary", map[string]any{"course": 93095, "recording": 1}, "login canvas"},
		{"list_sjtu_share_materials", map[string]any{"course": 101}, "login share"},
		{"list_sjtu_share_materials", map[string]any{"course": 1, "class": 2, "unarchived": true}, "参数无效"},
		{"get_sjtu_share_material_feedback", map[string]any{"id": 7}, "login share"},
		{"get_sjtu_share_material_feedback", map[string]any{"id": 7, "commentId": 2, "page": 1}, "login share"},
		{"get_sjtu_share_material_feedback", map[string]any{"id": 7, "page": 0}, "参数无效"},
		{"purchase_sjtu_share_material", map[string]any{"id": 1}, "login share"},
		{"purchase_sjtu_share_material", map[string]any{"id": 1, "expectedPoints": 0}, "login share"},
		{"purchase_sjtu_share_material", map[string]any{"id": 1, "expectedPoints": -1}, "参数无效"},
		{"download_sjtu_share_material", map[string]any{"id": 1}, "login share"},
		{"download_sjtu_share_material", map[string]any{"id": 1, "output": "课程/课件.pdf"}, "login share"},
		{"download_sjtu_share_material", map[string]any{"id": 0}, "参数无效"},
		{"list_canvas_events", map[string]any{"course": 8}, "login canvas"},
		{"list_canvas_courses", map[string]any{}, "login canvas"},
		{"get_canvas_syllabus", map[string]any{"course": 8}, "login canvas"},
		{"list_canvas_assignment_groups", map[string]any{"course": 8}, "login canvas"},
		{"list_canvas_assignment_groups", map[string]any{"course": 0}, "参数无效"},
		{"list_canvas_assignment_grades", map[string]any{"course": 0}, "参数无效"},
		{"list_canvas_assignment_grades", map[string]any{"course": 8, "query": "期中"}, "login canvas"},
		{"list_canvas_quizzes", map[string]any{"course": 8, "query": "随堂", "page": 1, "limit": 10}, "login canvas"},
		{"list_canvas_quizzes", map[string]any{"course": 0}, "参数无效"},
		{"list_canvas_discussions", map[string]any{"course": 8, "unreadOnly": true, "query": "复习"}, "login canvas"},
		{"list_canvas_discussions", map[string]any{"course": 0}, "参数无效"},
		{"list_canvas_recent_announcements", map[string]any{"days": 0}, "参数无效"},
		{"list_canvas_recent_announcements", map[string]any{"days": 2, "query": "复习"}, "login canvas"},
		{"list_canvas_folders", map[string]any{"course": 8, "folder": 11, "query": "课件"}, "login canvas"},
		{"list_canvas_folders", map[string]any{"course": 8, "folder": 0}, "参数无效"},
		{"list_canvas_files", map[string]any{"course": 8, "folder": 12}, "login canvas"},
		{"list_canvas_files", map[string]any{"course": 8, "folder": 0}, "参数无效"},
		{"download_canvas_file", map[string]any{"course": 8, "file": 4, "confirmSave": false}, "明文"},
		{"download_canvas_file", map[string]any{"course": 8, "file": 0, "confirmSave": true}, "参数无效"},
		{"download_canvas_file", map[string]any{"course": 8, "file": 4, "confirmSave": true}, "login canvas"},
		{"download_canvas_file", map[string]any{"course": 8, "file": 4, "assignment": 0, "confirmSave": true}, "参数无效"},
		{"download_canvas_file", map[string]any{"course": 8, "file": 4, "assignment": 6, "confirmSave": true}, "login canvas"},
		{"list_canvas_modules", map[string]any{"course": 8, "query": "复习"}, "login canvas"},
		{"list_canvas_module_items", map[string]any{"course": 8, "module": 42, "page": 1}, "login canvas"},
		{"list_canvas_pages", map[string]any{"course": 8}, "login canvas"},
		{"read_canvas_page", map[string]any{"course": 8, "slug": "reading-one", "confirmView": false}, "章节进度"},
		{"read_canvas_page", map[string]any{"course": 8, "slug": "reading-one", "confirmView": true}, "login canvas"},
		{"get_canvas_assignment_requirements", map[string]any{"course": 8, "assignment": 9}, "login canvas"},
		{"get_canvas_assignment_requirements", map[string]any{"course": 0, "assignment": 9}, "参数无效"},
		{"get_canvas_assignment_requirements", map[string]any{"course": 8, "assignment": -1}, "参数无效"},
		{"get_canvas_assignment_summary", map[string]any{}, "login canvas"},
		{"get_canvas_assignment_summary", map[string]any{"course": nil}, "login canvas"},
		{"get_canvas_assignment_summary", map[string]any{"course": 8}, "login canvas"},
		{"get_canvas_assignment_summary", map[string]any{"course": 0}, "参数无效"},
		{"list_canvas_deadlines", map[string]any{"course": 8, "days": 7, "start": "2027-01-01", "limit": 20}, "login canvas"},
		{"list_canvas_missing_assignments", map[string]any{"submittable": true, "page": 1, "query": "复习"}, "login canvas"},
		{"search_jcourse_courses", map[string]any{}, "login jcourse"},
		{"get_sjtu_teaching_week", map[string]any{"date": "2027-09-06"}, "内置校历覆盖"},
		{"get_sjtu_academic_calendar", map[string]any{"year": "2027-2028"}, "内置校历仅含"},
		{"list_my_jcourse_courses", map[string]any{"kind": "ignored", "limit": 0}, "参数无效"},
		{"list_my_jcourse_courses", map[string]any{"kind": "followed", "page": 0}, "参数无效"},
		{"list_my_jcourse_courses", map[string]any{"kind": "enrolled", "semester": "2025-2026-1"}, "login jcourse"},
		{"list_jcourse_filters", map[string]any{"scope": "teachers"}, "login jcourse"},
		{"search_jcourse_courses", map[string]any{"query": "数学", "teacher": 23, "categories": []string{"CORE", "ELECTIVE"}, "hasReview": false, "credit": 2.5}, "login jcourse"},
		{"search_jcourse_teachers", map[string]any{"title": "教授"}, "login jcourse"},
		{"list_jcourse_hot_courses", map[string]any{"period": "month", "limit": 3}, "login jcourse"},
		{"list_jcourse_hot_courses", map[string]any{"limit": 0}, "参数无效"},
		{"get_jcourse_review_trend", map[string]any{"course": 42}, "login jcourse"},
		{"list_jcourse_filters", map[string]any{"scope": "reviews", "course": 42}, "login jcourse"},
		{"list_jcourse_reviews", map[string]any{"course": 42, "rating": 5, "orderBy": "like_count"}, "login jcourse"},
		{"search_jcourse_reviews", map[string]any{"followedOnly": true, "query": "项目", "orderBy": "created_at"}, "login jcourse"},
		{"get_jcourse_review", map[string]any{"id": 72}, "login jcourse"},
		{"list_shuiyuan_categories", map[string]any{}, "login shuiyuan"},
		{"list_sjtu_mail_folders", map[string]any{}, "login mail"},
		{"count_sjtu_mail", map[string]any{"flagged": true, "unread": true, "subject": "通知"}, "login mail"},
		{"count_sjtu_mail", map[string]any{"before": "2026-02-30"}, "参数无效"},
		{"search_sjtu_mail", map[string]any{"flagged": true, "from": "test", "limit": 3}, "login mail"},
	} {
		res, err := clientSess.CallTool(ctx, &mcp.CallToolParams{Name: call.name, Arguments: call.args})
		if err != nil {
			t.Fatalf("%s transport error: %v", call.name, err)
		}
		if !res.IsError {
			t.Fatalf("%s should return IsError=true when signed out", call.name)
		}
		if tc, ok := res.Content[0].(*mcp.TextContent); !ok || !strings.Contains(tc.Text, call.want) {
			t.Fatalf("%s error text %q missing %q", call.name, tc.Text, call.want)
		}
	}
}
