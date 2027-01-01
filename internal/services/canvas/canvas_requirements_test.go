package canvas

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
)

func TestCanvasAssignmentRequirements(t *testing.T) {
	const body = `[{"id":6,"course_id":8,"published":true,"locked_for_user":false,
		"name":"实验报告","description":"<p>交一份报告</p><img src='secret-marker'><a href='secret-marker'>附件</a><p>https://oc.sjtu.edu.cn/x?key=secret-marker</p>",
		"unlock_at":"2026-12-30T16:00:00Z","due_at":"2027-01-01T15:59:00Z","lock_at":"2027-01-03T08:00:00+08:00",
		"submission_types":["online_upload","online_text_entry","online_upload"], "allowed_extensions":[".pdf","docx","tar.gz"],"allowed_attempts":2,
		"rubric":[{"description":"实验过程","long_description":"<b>图表清晰</b>","points":97.5,"ratings":[{"description":"secret-marker"}]},
			{"description":"比较结果 /path?key=secret-marker"}],
		"html_url":"secret-marker","submission":{"score":97.5,"body":"secret-marker"},"user_id":44566,"external_tool_tag_attributes":{"url":"secret-marker"}}]`
	calls := 0
	c := canvasFixture(t, func(r *http.Request) (*http.Response, error) {
		calls++
		q := r.URL.Query()
		if r.URL.Path != "/api/v1/courses/8/assignments" || len(q) != 2 || !slices.Equal(q["assignment_ids[]"], []string{"6"}) || q.Get("override_assignment_dates") != "true" {
			t.Fatal(r.URL)
		}
		return servicetest.JSON(200, body), nil
	})
	out, text, err := c.GetCanvasAssignmentRequirements(t.Context(), CanvasRequirementsQuery{Course: 8, Assignment: 6})
	if err != nil || calls != 1 || out.ID != 6 || out.CourseID != 8 || out.Name != "实验报告" || out.URL != canvasOrigin+"/courses/8/assignments/6" ||
		out.UnlockAt != "2026-12-31T00:00:00+08:00" || out.DueAt != "2027-01-01T23:59:00+08:00" || out.LockAt != "2027-01-03T08:00:00+08:00" ||
		!slices.Equal(out.SubmissionMethods, []string{"上传文件", "在线文本"}) || !slices.Equal(out.AllowedExtensions, []string{"pdf", "docx", "tar.gz"}) ||
		out.AllowedAttempts == nil || *out.AllowedAttempts != 2 || out.CriteriaTotal != 2 || len(out.Criteria) != 2 || out.Criteria[0] != "实验过程 图表清晰" {
		t.Fatal(out, text, err)
	}
	raw, _ := json.Marshal(out)
	for _, s := range []string{"secret-marker", "97.5", "44566", "<p>", "<img", "<b>", "?key="} {
		if strings.Contains(string(raw)+text, s) {
			t.Fatal(s, string(raw), text)
		}
	}
	for _, s := range []string{"作业设置允许提交 2 次", "交一份报告", "实验过程", "比较结果", "pdf、docx、tar.gz", "开放", "截止", "关闭", "图片"} {
		if !strings.Contains(text, s) {
			t.Fatal(s, text)
		}
	}
}

func TestCanvasClosedAssignmentVisibility(t *testing.T) {
	const record = `[{"course_id":8,"id":6,"name":"作业","published":true,"locked_for_user":true,
		"lock_info":{"can_view":true,"lock_at":"2026-11-15T15:59:59Z"},
		"description":"<a href='/courses/8/files/43?wrap=1'>题目.pdf</a>"}]`
	body := record
	c := canvasFixture(t, func(*http.Request) (*http.Response, error) {
		return servicetest.JSON(200, body), nil
	})
	q := CanvasRequirementsQuery{Course: 8, Assignment: 6}
	got, text, err := c.GetCanvasAssignmentRequirements(t.Context(), q)
	if err != nil || !got.Locked || len(got.LinkedFiles) != 1 || got.LinkedFiles[0].ID != 43 || !strings.Contains(text, "作业已锁定") || strings.Contains(text, "list_canvas_files") {
		t.Fatal(got, text, err)
	}
	for _, body = range []string{
		strings.Replace(record, `"can_view":true`, `"can_view":false`, 1),
		strings.Replace(record, `"can_view":true,`, "", 1),
		strings.Replace(record, `"can_view":true`, `"can_view":true,"context_module":{"id":7}`, 1),
		strings.Replace(record, `"published":true`, `"published":false`, 1),
	} {
		if out, text, err := c.GetCanvasAssignmentRequirements(t.Context(), q); out != nil || text != "" || !core.IsFailureCode(err, core.ErrDenied) {
			t.Fatal(out, text, err)
		}
	}
}

func TestCanvasAssignmentScopeAndLimits(t *testing.T) {
	const meta = `"course_id":8,"id":6,"published":true,"locked_for_user":false,"name":"作业"`
	const one = `[{` + meta + `}]`
	q := CanvasRequirementsQuery{Course: 8, Assignment: 6}
	var body, next string
	c := canvasFixture(t, func(r *http.Request) (*http.Response, error) {
		if body == "" {
			t.Fatal("invalid args made a request")
		}
		resp := servicetest.JSON(200, body)
		resp.Header.Set("Link", next)
		return resp, nil
	})
	for _, bad := range []CanvasRequirementsQuery{{Assignment: 6}, {Course: 8}, {Course: 8, Assignment: -1}} {
		if _, _, err := c.GetCanvasAssignmentRequirements(t.Context(), bad); !core.IsFailureCode(err, core.ErrUsage) {
			t.Fatal(bad, err)
		}
	}
	for _, body = range []string{`null`, `[]`, `{}`, `[{` + meta + `,"allowed_attempts":0}]`, strings.Replace(one, `"id":6`, `"id":5`, 1), strings.Replace(one, `"course_id":8`, `"course_id":9`, 1),
		strings.Replace(one, "published", "not_published", 1), strings.Replace(one, "locked_for_user", "not_known", 1),
		strings.Replace(one, "false", "true", 1), strings.Replace(one, "true", "false", 1), `[{` + meta + `},{` + meta + `}]`, `[{` + meta + `,"allowed_attempts":-2}]`,
		`[{` + meta + `,"lock_at":"secret-marker"}]`, `[{` + meta + `,"submission_types":["online_upload"],"allowed_extensions":["pdf?key=secret-marker"]}]`} {
		if out, text, err := c.GetCanvasAssignmentRequirements(t.Context(), q); out != nil || text != "" || err == nil || strings.Contains(err.Error(), "secret-marker") {
			t.Fatal(body, out, text, err)
		}
	}
	body = one
	next = `</api/v1/courses/8/assignments?page=2>; rel="next"`
	if _, _, err := c.GetCanvasAssignmentRequirements(t.Context(), q); !core.IsFailureCode(err, core.ErrResponse) {
		t.Fatal(err)
	}
	next = ""
	for _, kinds := range []string{`["online_quiz"]`, `["external_tool"]`, `["none"]`, `["on_paper"]`, `["discussion_topic"]`, `["online_text_entry","secret-marker"]`, `[]`} {
		body = `[{` + meta + `,"submission_types":` + kinds + `,"allowed_extensions":["secret-marker"],"allowed_attempts":-1}]`
		p, text, err := c.GetCanvasAssignmentRequirements(t.Context(), q)
		raw, _ := json.Marshal(p)
		if err != nil || p.AllowedAttempts != nil || strings.Contains(string(raw)+text, "secret-marker") || strings.Contains(string(raw), "allowedAttempts") || strings.Contains(text, "不限") {
			t.Fatal(kinds, text, err)
		}
		if (strings.Contains(kinds, "online_quiz") || strings.Contains(kinds, "external_tool")) && !strings.Contains(text, "另有限制") {
			t.Fatal(kinds, text)
		}
	}
	body = `[{` + meta + `,"submission_types":["online_text_entry"],"allowed_extensions":["secret-marker"],"allowed_attempts":-1,"description":"` + strings.Repeat("汉", 12002) + `","rubric":[` + strings.Repeat(`{"description":"论证"},`, 30) + `{"description":"secret-marker"}]}]`
	out, text, err := c.GetCanvasAssignmentRequirements(t.Context(), q)
	if err != nil || len(out.Criteria) != 30 || out.CriteriaTotal != 31 || len([]rune(out.Description)) != 12001 || !strings.HasSuffix(out.Description, "…") ||
		len(out.AllowedExtensions) != 0 || strings.Contains(text, "secret-marker") || !strings.Contains(text, "不限提交次数") || !strings.Contains(text, "未提供截止时间") {
		t.Fatal(err)
	}
}

func TestCanvasRejectedAssignmentID(t *testing.T) {
	c := canvasFixture(t, func(*http.Request) (*http.Response, error) {
		return servicetest.JSON(http.StatusBadRequest, `{"message":"Invalid assignment_ids: secret-marker"}`), nil
	})
	out, text, err := c.GetCanvasAssignmentRequirements(t.Context(), CanvasRequirementsQuery{Course: 8, Assignment: 6})
	if out != nil || text != "" || !core.IsFailureCode(err, core.ErrResponse) || !strings.Contains(err.Error(), "重新选择编号") || strings.Contains(err.Error(), "secret-marker") {
		t.Fatal(out, text, err)
	}
}
