package canvas

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
)

func TestCanvasPostedGradesAreSeparateAndPersonal(t *testing.T) {
	const first = `[{"id":1,"course_id":8,"published":true,"muted":true,"name":"Lab 零分","points_possible":100,"submission":{"user_id":99,"assignment_id":1,"grade":"0","score":0,"posted_at":"2026-11-02T16:01:00Z","grade_matches_current_submission":true,"body":"secret-marker","entered_grade":"secret-marker"}},
	{"id":2,"course_id":8,"published":true,"name":"Lab 暂不公布","submission":{"user_id":99,"assignment_id":2,"workflow_state":"graded","score":37.125,"grade":"secret-marker","posted_at":null}},
	{"id":3,"course_id":8,"published":true,"name":"Lab 将来","submission":{"user_id":99,"assignment_id":3,"score":37.125,"grade":"secret-marker","posted_at":"2027-01-01T16:10:00Z"}},
	{"id":4,"course_id":8,"published":true,"name":"Lab 豁免","submission":{"user_id":99,"assignment_id":4,"score":37.125,"posted_at":"2026-11-02T16:01:00Z","excused":true}},
	{"id":5,"course_id":8,"published":false,"name":"Lab 草稿","submission":{"user_id":99,"assignment_id":5,"score":37.125,"posted_at":"2026-11-02T16:01:00Z"}},
	{"id":6,"course_id":8,"published":true,"muted":true,"name":"Lab 隐藏","submission":{"user_id":99,"assignment_id":6,"score":37.125,"posted_at":null}},
	{"id":7,"course_id":8,"published":true,"name":"Lab 暂无","submission":{"user_id":99,"assignment_id":7,"score":null,"posted_at":"2026-11-02T16:01:00Z"}}]`
	const last = `[{"id":8,"course_id":8,"published":true,"name":"Lab 等级","submission":{"user_id":99,"assignment_id":8,"grade":"B+","score":null,"posted_at":"2026-12-01T16:01:00Z","grade_matches_current_submission":false,"submission_comments":["secret-marker"]}},
	{"id":9,"course_id":8,"published":true,"name":"期中","submission":{"user_id":99,"assignment_id":9,"grade":"A-","score":82.25,"posted_at":"2026-12-01T16:01:00Z"}}]`
	payload := last
	calls := 0
	c := canvasFixture(t, func(r *http.Request) (*http.Response, error) {
		calls++
		switch r.URL.RequestURI() {
		case "/api/v1/users/self/profile":
			return servicetest.JSON(200, `{"id":99,"email":"secret-marker"}`), nil
		case "/api/v1/courses/8/assignments?include%5B%5D=submission&per_page=50":
			res := servicetest.JSON(200, first)
			res.Header.Set("Link", `<https://oc.sjtu.edu.cn/api/v1/courses/8/assignments?include%5B%5D=submission&page=2&per_page=50>; rel="next"`)
			return res, nil
		case "/api/v1/courses/8/assignments?include%5B%5D=submission&page=2&per_page=50":
			return servicetest.JSON(200, payload), nil
		default:
			t.Fatal(r.URL)
			return nil, nil
		}
	})
	for _, q := range []CanvasCourseQuery{{}, {Course: 8, Limit: 51}, {Course: 8, Query: " "}} {
		if _, _, err := c.ListCanvasAssignmentGrades(t.Context(), q); !core.IsFailureCode(err, core.ErrUsage) || calls != 0 {
			t.Fatal(q, err)
		}
	}
	q := CanvasCourseQuery{Course: 8, Query: "ＬＡＢ", Limit: 1}
	p, text, err := c.ListCanvasAssignmentGrades(t.Context(), q)
	raw, _ := json.Marshal(p)
	if err != nil || calls != 3 || len(p.Items) != 1 || p.NextPage == nil || *p.NextPage != 2 || p.Items[0].PostedAt != "2026-11-03T00:01:00+08:00" || p.Items[0].Score == nil || *p.Items[0].Score != 0 || !strings.Contains(text, "得分 0") || strings.Contains(text+string(raw), "secret-marker") {
		t.Fatal(p, text, err)
	}
	q.Page = 2
	p, text, err = c.ListCanvasAssignmentGrades(t.Context(), q)
	raw, _ = json.Marshal(p)
	if err != nil || len(p.Items) != 1 || p.NextPage != nil || p.Items[0].ID != 8 || p.Items[0].Score != nil || !strings.Contains(text, "B+") || !strings.Contains(text, "之前的提交") || strings.Contains(text+string(raw), "secret-marker") {
		t.Fatal(p, text, err)
	}
	q = CanvasCourseQuery{Course: 8}
	p, text, err = c.ListCanvasAssignmentGrades(t.Context(), q)
	raw, _ = json.Marshal(p)
	if err != nil || len(p.Items) != 3 || !strings.Contains(text, "82.25") || strings.Contains(text+string(raw), "37.125") || strings.Contains(text+string(raw), "user_id") {
		t.Fatal(p, text, err)
	}
	ordinary, text, err := c.ListCanvasAssignments(t.Context(), CanvasListQuery(q))
	raw, _ = json.Marshal(ordinary)
	if err != nil || strings.Contains(text+string(raw), "82.25") || strings.Contains(text+string(raw), "secret-marker") {
		t.Fatal(ordinary, text, err)
	}
	for _, bad := range []string{strings.Replace(last, `"user_id":99`, `"user_id":999`, 1), strings.Replace(last, `"course_id":8`, `"course_id":18`, 1), strings.Replace(last, `"assignment_id":8`, `"assignment_id":18`, 1)} {
		payload = bad
		if p, text, err := c.ListCanvasAssignmentGrades(t.Context(), q); !core.IsFailureCode(err, core.ErrResponse) || len(p.Items) > 0 || text != "" {
			t.Fatal(p, text, err)
		}
	}
}

func TestCanvasOutlineLinksAndLength(t *testing.T) {
	for _, raw := range []string{
		"教材：https://files.invalid/a?token=secret，期末占60%。",
		"教材：/a?name=书，参数&amp;token=secret，期末占60%。",
	} {
		if got := canvasPlainText(raw, 12000); got != "教材：[含参数的链接已省略]，期末占60%。" {
			t.Fatal(got)
		}
	}
	if got := canvasPlainText(strings.Repeat("/x?0 ", 2400), 12000); len([]rune(strings.TrimSuffix(got, "…"))) != 12000 || !strings.HasSuffix(got, "…") {
		t.Fatal(len([]rune(got)))
	}
}

func TestCanvasSyllabusProjectsTextOnly(t *testing.T) {
	body := `{"id":8,"name":"线性代数","syllabus_body":"<p>课前阅读</p><a href='?token=secret-marker'>大纲</a><p>https://files.invalid/path?key=secret-marker</p><img src='secret-marker'><script>secret-marker</script>","enrollments":[{"user_id":1,"grades":"secret-marker"}]}`
	c := canvasFixture(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/api/v1/courses/8" || r.URL.Query().Get("include[]") != "syllabus_body" || len(r.URL.Query()) != 1 {
			t.Fatal(r.URL)
		}
		return servicetest.JSON(200, body), nil
	})
	q := CanvasOutlineQuery{Course: 8}
	item, text, err := c.CanvasSyllabus(t.Context(), q)
	dump, _ := json.Marshal(item)
	if err != nil || item.Name != "线性代数" || item.URL != canvasOrigin+"/courses/8/assignments/syllabus" || !strings.Contains(text, "课前阅读") || strings.Contains(text+string(dump), "secret-marker") {
		t.Fatal(item, text, err)
	}
	body = `{"id":8,"syllabus_body":"<img src='secret-marker'>"}`
	if _, text, err := c.CanvasSyllabus(t.Context(), q); err != nil || !strings.Contains(text, "未返回可提取") || strings.Contains(text, "secret-marker") {
		t.Fatal(text, err)
	}
	body = `{"id":9,"syllabus_body":"secret-marker"}`
	if p, text, err := c.CanvasSyllabus(t.Context(), q); !core.IsFailureCode(err, core.ErrResponse) || text != "" || p != nil {
		t.Fatal(p, text, err)
	}
}

func TestCanvasCourseGroupWeights(t *testing.T) {
	course := `{"id":8,"apply_assignment_group_weights":true,"syllabus_body":"secret-marker"}`
	last := `[{"id":12,"name":"附加","group_weight":0},{"id":13,"name":"未知"}]`
	calls := 0
	c := canvasFixture(t, func(r *http.Request) (*http.Response, error) {
		calls++
		switch r.URL.Path {
		case "/api/v1/courses/8":
			if r.URL.RawQuery != "" {
				t.Fatal(r.URL)
			}
			return servicetest.JSON(200, course), nil
		case "/api/v1/courses/8/assignment_groups":
			if r.URL.Query().Has("include[]") || r.URL.Query().Get("per_page") != "50" {
				t.Fatal(r.URL)
			}
			if r.URL.Query().Get("page") != "" {
				return servicetest.JSON(200, last), nil
			}
			resp := servicetest.JSON(200, `[{"id":10,"name":"实验","group_weight":35.5,"rules":{"drop_lowest":2,"drop_highest":1,"never_drop":[32,33]},"assignments":[{"name":"secret-marker"}]}]`)
			resp.Header.Set("Link", `<?page=2&per_page=50>; rel="next"`)
			return resp, nil
		case "/api/v1/courses/8/assignments":
			return servicetest.JSON(200, `[{"id":32,"name":"实验报告","course_id":8,"assignment_group_id":10,"description":"https://files.invalid/doc?verifier=secret-marker"}]`), nil
		default:
			t.Fatal(r.URL)
			return nil, nil
		}
	})
	if _, _, err := c.CanvasAssignmentGroups(t.Context(), CanvasOutlineQuery{}); !core.IsFailureCode(err, core.ErrUsage) || calls != 0 {
		t.Fatal(err, calls)
	}
	q := CanvasOutlineQuery{Course: 8}
	p, text, err := c.CanvasAssignmentGroups(t.Context(), q)
	dump, _ := json.Marshal(p)
	if err != nil || len(p.Items) != 3 || p.Items[1].Weight == nil || *p.Items[1].Weight != 0 || p.Items[2].Weight != nil || strings.Contains(string(dump)+text, "secret-marker") || calls != 3 {
		t.Fatal(p, text, err, calls)
	}
	for _, want := range []string{"权重 35.5%", "权重 0%", "未提供权重", "舍弃最低 2 项", "舍弃最高 1 项", "始终保留作业 [32 33]"} {
		if !strings.Contains(text, want) {
			t.Fatal(want, text)
		}
	}
	a, text, err := c.ListCanvasAssignments(t.Context(), CanvasListQuery{Course: 8})
	if err != nil || len(a.Items) != 1 || a.Items[0].GroupID != p.Items[0].ID || !strings.Contains(text, "作业 32 · 分组 10") || strings.Contains(text, "secret-marker") {
		t.Fatal(a, text, err)
	}
	for _, v := range []string{`{"id":8,"apply_assignment_group_weights":false}`, `{"id":8}`} {
		course = v
		p, text, err = c.CanvasAssignmentGroups(t.Context(), q)
		dump, _ = json.Marshal(p)
		if err != nil || !strings.Contains(text, "已省略权重") || strings.Contains(text, "%") || strings.Contains(string(dump), "weightPercent") {
			t.Fatal(p, text, err)
		}
	}
	for _, v := range []string{`[{"id":10,"name":"重复"}]`, `[{"id":11,"name":"错误","rules":{"never_drop":[0]}}]`} {
		last = v
		if p, text, err := c.CanvasAssignmentGroups(t.Context(), q); !core.IsFailureCode(err, core.ErrResponse) || p != nil || text != "" {
			t.Fatal(p, text, err)
		}
	}
}
