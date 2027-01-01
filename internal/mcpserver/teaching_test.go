package mcpserver

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/teaching"
)

// The SDK, stored session, request building, and result projection are real.
// Only the OS keyring and the school's HTTP responses are replaced.
type teachingKeyring struct{ key []byte }

func (r *teachingKeyring) Get(_, _ string) ([]byte, error) {
	if r.key == nil {
		return nil, core.ErrSecretMissing
	}
	return r.key, nil
}
func (r *teachingKeyring) Set(_, _ string, value []byte) error { r.key = value; return nil }
func (r *teachingKeyring) Delete(_, _ string) error            { r.key = nil; return nil }

type teachingStep struct {
	route  string
	fields map[string]string
	body   string
}

type teachingTransport struct {
	t     *testing.T
	steps []teachingStep
}

func (m *teachingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	route := req.Method + " " + req.URL.Path
	if len(m.steps) == 0 || m.steps[0].route != route {
		m.t.Errorf("unexpected request %s", route)
		return nil, fmt.Errorf("unexpected request")
	}
	step := m.steps[0]
	m.steps = m.steps[1:]
	if strings.HasPrefix(req.URL.Path, "/gsapp/sys/wdksapp/") {
		if req.URL.Scheme+"://"+req.URL.Host != "https://yjs.sjtu.edu.cn" || req.Header.Get("Cookie") != "" {
			m.t.Errorf("incorrect graduate portal or leaked undergraduate cookie for %s", route)
		}
	} else if req.URL.Scheme+"://"+req.URL.Host != core.TeachingOrigin || req.Header.Get("Cookie") != "sid=hiddenFixture" {
		m.t.Errorf("missing authenticated school request for %s", route)
	}
	values := req.URL.Query()
	if req.Body != nil {
		if err := req.ParseForm(); err != nil {
			m.t.Errorf("parse request: %v", err)
		}
		values = req.Form
	}
	for name, want := range step.fields {
		if !values.Has(name) || values.Get(name) != want {
			m.t.Errorf("%s field %q = %q, want %q", route, name, values.Get(name), want)
		}
	}
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(step.body))}, nil
}

func TestTeacherRequestsNeverUseStudentEndpoints(t *testing.T) {
	ctx := t.Context()
	store := &core.Store{HomeDir: t.TempDir(), Keyring: &teachingKeyring{}}
	svc := services.NewClient(store)
	mock := &teachingTransport{t: t}
	svc.HTTP.Transport = mock
	client := testClient(t, svc)
	jar := core.NewCookieJar([]core.CookieRecord{{Name: "sid", Value: "hiddenFixture", Domain: "i.sjtu.edu.cn", Path: "/", Secure: true}})
	jar.Role = core.RoleTeacher
	if err := store.SaveTeachingSession(ctx, jar); err != nil {
		t.Fatal(err)
	}
	inputs := map[string]map[string]any{
		"exam_schedule":             {},
		"export_sjtu_exam_calendar": {"confirmSave": true},
		"grades":                    {},
		"grade_details":             {"semester": "2026-2027-1"},
		"gpa":                       {"startSemester": "2025-2026-1", "endSemester": "2026-2027-1"},
		"study_progress":            {},
	}
	for name, input := range inputs {
		res, err := client.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: input})
		roles := teaching.TeachingToolRoles(name)
		if !slices.Contains(roles, core.RoleStudent) || slices.Contains(roles, core.RoleTeacher) || err != nil || !res.IsError || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, "教师") {
			t.Fatalf("student-only %s: %+v %v", name, res, err)
		}
	}
	graduateRes, err := client.CallTool(ctx, &mcp.CallToolParams{Name: "exam_schedule", Arguments: map[string]any{"graduate": true}})
	if err != nil || !graduateRes.IsError || !strings.Contains(graduateRes.Content[0].(*mcp.TextContent).Text, "教师") {
		t.Fatalf("student-only graduate exams: %+v %v", graduateRes, err)
	}
	for _, tc := range []struct {
		name  string
		input map[string]any
		want  string
	}{
		{"get_sjtu_timetable", map[string]any{"semester": "2026-2027-1"}, `"courseName":"算法"`},
		{"list_sjtu_free_periods", map[string]any{"date": "2026-09-14"}, `"scheduled":1`},
		{"export_sjtu_timetable_calendar", map[string]any{"semester": "2026-2027-1", "week": "all", "confirmSave": true}, `"events":2`},
	} {
		if !slices.Equal(teaching.TeachingToolRoles(tc.name), []string{core.RoleStudent, core.RoleGraduate, core.RoleTeacher}) {
			t.Fatalf("teacher timetable unavailable: %s", tc.name)
		}
		tc.input["graduate"] = true
		params := &mcp.CallToolParams{Name: tc.name, Arguments: tc.input}
		res, err := client.CallTool(ctx, params)
		if err != nil || !res.IsError || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, "教师") {
			t.Fatalf("graduate query with teacher role %s: %+v %v", tc.name, res, err)
		}
		delete(tc.input, "graduate")
		mock.steps = []teachingStep{{
			"POST /kbcx/jskbcx_cxJsKb1.html",
			map[string]string{"gnmkdm": "N2150", "xnm": "2026", "xqm": "3"},
			`{"kbList":[{"kcmc":"算法","xqj":"1","jc":"1-2节","zcd":"1-2周","jgh":"hiddenFixture"}]}`,
		}}
		res, err = client.CallTool(ctx, params)
		if err != nil || res.IsError || len(mock.steps) != 0 {
			t.Fatalf("teacher query %s: %+v %v", tc.name, res, err)
		}
		data, err := json.Marshal(res.StructuredContent)
		body := res.Content[0].(*mcp.TextContent).Text
		if err != nil || !strings.Contains(string(data), tc.want) || !strings.Contains(body, "教师") || strings.Contains(string(data)+body, "hiddenFixture") {
			t.Fatalf("teacher result %s: %s %s %v", tc.name, data, body, err)
		}
	}
	mock.steps = []teachingStep{{"POST /kckgl/kcdgwh_cxKcdgwhIndex.html", nil, `{"totalResult":0,"totalPage":0,"items":[]}`}}
	res, err := client.CallTool(ctx, &mcp.CallToolParams{Name: "syllabi", Arguments: map[string]any{"course": "CS01"}})
	if err != nil || res.IsError || len(mock.steps) != 0 {
		t.Fatalf("shared course lookup: %+v %v", res, err)
	}
}

func TestGraduateToolsUseSavedIdentity(t *testing.T) {
	ctx := t.Context()
	store := &core.Store{HomeDir: t.TempDir(), Keyring: &teachingKeyring{}}
	svc := services.NewClient(store)
	mock := &teachingTransport{t: t}
	svc.HTTP.Transport = mock
	client := testClient(t, svc)
	if err := store.SaveTeachingSession(ctx, &core.CookieJar{Role: core.RoleGraduate}); err != nil {
		t.Fatal(err)
	}
	// The MCP process was started before login. No unsupported tool should
	// contact the undergraduate portal, even when called directly by name.
	for name, args := range map[string]map[string]any{
		"export_sjtu_exam_calendar": {"confirmSave": true},
		"grades":                    {},
		"grade_details":             {"semester": "2026-2027-1"},
		"gpa":                       {"startSemester": "2025-2026-1", "endSemester": "2026-2027-1"},
		"study_progress":            {},
		"training_plan":             {"cohort": "2024", "major": "计算机"},
		"program_plans":             {"cohort": "2024"},
		"download_plan":             {"cohort": "2024", "programId": "plan"},
		"course_equivalences":       {"course": "CS01"},
		"offerings":                 {"course": "CS01"},
		"syllabi":                   {"course": "CS01"},
		"syllabus":                  {"syllabusId": "outline"},
		"teaching_progress":         {"courseCode": "CS01", "week": 6},
	} {
		res, err := client.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil || !res.IsError || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, "研究生") ||
			slices.Contains(teaching.TeachingToolRoles(name), core.RoleGraduate) {
			t.Errorf("%s: %+v %v", name, res, err)
		}
	}
	mock.steps = []teachingStep{
		{"GET /gsapp/sys/wdksapp/*default/index.do", nil, `<script>var userId="fixture";</script>`},
		{"POST /gsapp/sys/wdksapp/modules/ksxxck/wdksxxcx.do", nil, `{"code":"0","datas":{"wdksxxcx":{"totalSize":0,"pageNumber":1,"pageSize":10,"extParams":{"code":1,"totalPage":0},"rows":[]}}}`},
	}
	res, err := client.CallTool(ctx, &mcp.CallToolParams{Name: "exam_schedule", Arguments: map[string]any{}})
	if err != nil || res.IsError || len(mock.steps) != 0 {
		t.Fatalf("default graduate exams: %+v %v", res, err)
	}
}

func TestTeachingToolsViaMCP(t *testing.T) {
	type args = map[string]any
	type fields = map[string]string
	page := func(item string) string { return `{"totalResult":1,"totalPage":1,"items":[` + item + `]}` }
	const score = `{"xnm":"2024","xqm":"3","kch":"CS01","kcmc":"算法","cj":"A","jd":"4.0","bfzcj":90,"xh":"hiddenFixture"}`
	classes := teachingStep{"POST /cjcx/cjcx_cxXsKcList.html", fields{"xqm": "16"}, `{"totalResult":2,"totalPage":1,"items":[
		{"kch":"CS01","kcmc":"算法","jxbmc":"二班","jxb_id":"hiddenFixture-2"},
		{"kch":"CS01","kcmc":"算法","jxbmc":"一班","jxb_id":"hiddenFixture-1","zpcj":90}]}`}
	rules := teachingStep{"GET /cjpmtj/gpapmtj_cxGpaxjfcxIndex.html", fields{"layout": "default"}, `
		<button id="btn_tj"></button>
		<select id="qsXnxq"><option value="202403"></option></select>
		<select id="zzXnxq"><option value="202512"></option></select>
		<input id="tjfw" value="njzy"><input id="cjblws"><input id="jdblws"><input id="tjqckc_id">
		<input type="radio" name="cjxzm" value="last" checked><input type="checkbox" name="atjc" value="1">
		<select id="cjcx"><option value="qbkc">全部课程</option><option value="hxkc">核心课程</option></select>`}
	defaults := teachingStep{"GET /cjgl/common_cxGnzdxxList.html", fields{"gnmkdm": "N309130"}, `[
		{"zdm":"cjcx","szzlx":"2","szz":"hxkc"},{"zdm":"tjqckc","szzlx":"5","szz":"X1,X2"},
		{"zdm":"atjc","szzlx":"4","szz":"1"},{"zdm":"cjblws","szzlx":"1","szz":"3"},{"zdm":"jdblws","szzlx":"1","szz":"4"}]`}
	calculate := teachingStep{"POST /cjpmtj/gpapmtj_tjGpapmtj.html", fields{
		"qsXnxq": "202403", "zzXnxq": "202512", "kch_ids": "X1,X2", "xjzt": "1", "kcfw": "hxkc", "pjjdblws": "4", "sspjfblws": "3", "cjxzm": "last",
	}, `"统计成功！"`}
	gpa := args{"startSemester": "2024-2025-1", "endSemester": "2025-2026-2", "detail": "counted"}
	majors := teachingStep{"GET /xtgl/comm_cxZydmList.html", fields{"njdm_id": "2024"}, `[{"zymc":"计算机","zyh_id":"hiddenFixture-a"},{"zymc":"计算机科学","zyh_id":"hiddenFixture-b"}]`}
	programs := teachingStep{"POST /jxzxjhgl/jxzxjhck_cxJxzxjhckIndex.html", fields{"njdm_id": "2024"}, page(`{"jxzxjhxx_id":"plan","njdm":"2024","zymc":"计算机","fjm":"计划.pdf","fjsclj":"hiddenFixture-path"}`)}
	download := teachingStep{"POST /xtgl/file_cxDownFile.html", fields{"fjm": "计划.pdf", "fjsclj": "hiddenFixture-path"}, "%PDF-1.7\nexample"}
	graduateEntry := teachingStep{"GET /gsapp/sys/wdksapp/*default/index.do", nil, `<script>var pageMeta = {"models":[],"routes":{},"datas":{},"params":{"USERID":"hiddenFixture","USERNAME":"hiddenFixture-name","ROLEID":"hiddenFixture-role"}}; var userId = pageMeta.params.USERID;</script>`}
	graduateRow := `{"XH":"hiddenFixture","XM":"hiddenFixture-name","XNXQDM":"202609","SFFBKSAP":1,"KSAPWID":"hiddenFixture-id","KCMC":"课程甲","KCDM":"ABC01","KSSJMS":"2026-12-14 13:00-15:00","JASMC":"个人考场","KSDDMS":"hiddenFixture-其他考场","KSLXDM_DISPLAY":"闭卷","KSBH":"hiddenFixture-exam"}`
	graduatePage := func(row string) string {
		return `{"code":"0","datas":{"wdksxxcx":{"totalSize":1,"pageNumber":1,"pageSize":10,"extParams":{"code":1,"totalPage":1},"rows":[` + row + `]}}}`
	}
	graduateRoute := "POST /gsapp/sys/wdksapp/modules/ksxxck/wdksxxcx.do"
	for _, tc := range []struct {
		name, tool string
		input      args
		steps      []teachingStep
		want       []string
		fail       bool
	}{
		{"graduate exam", "exam_schedule", args{"graduate": true, "semester": "2026-2027-1"}, []teachingStep{graduateEntry, {graduateRoute, fields{"pageNumber": "1", "pageSize": "10"}, graduatePage(graduateRow)}}, []string{`"graduate":true`, "课程甲", "ABC01", "2026-12-14 13:00-15:00", "个人考场", "闭卷"}, false},
		{"graduate exam wrong owner", "exam_schedule", args{"graduate": true, "semester": "2026-2027-1"}, []teachingStep{graduateEntry, {graduateRoute, nil, graduatePage(strings.Replace(graduateRow, `"XH":"hiddenFixture"`, `"XH":"otherFixture"`, 1))}}, []string{"与本人"}, true},
		{"graduate exam unpublished", "exam_schedule", args{"graduate": true, "semester": "2026-2027-1"}, []teachingStep{graduateEntry, {graduateRoute, nil, graduatePage(strings.Replace(graduateRow, `"SFFBKSAP":1`, `"SFFBKSAP":0`, 1))}}, []string{"已发布"}, true},
		{"graduate exam wrong term", "exam_schedule", args{"graduate": true, "semester": "2026-2027-2"}, []teachingStep{graduateEntry, {graduateRoute, nil, graduatePage(graduateRow)}}, []string{"学期"}, true},
		{"graduate exam page validation", "exam_schedule", args{"graduate": true, "page": 0}, nil, []string{"页码"}, true},
		{"exam pagination", "exam_schedule", args{"semester": "2024-2025-2", "page": 2}, []teachingStep{
			{"POST /kwgl/kscx_cxXsksxxIndex.html", fields{"xnm": "2024", "xqm": "12", "queryModel.currentPage": "2", "queryModel.showCount": "30"},
				`{"totalPage":3,"totalResult":65,"items":[{"kcmc":"数学","kssj":"09:00","cdmc":"东上院","xh":"hiddenFixture"}]}`},
		}, []string{`"nextPage":3`, "东上院", "09:00", "Asia/Shanghai"}, false},
		{"grades", "grades", args{}, []teachingStep{
			{"POST /cjcx/cjcx_cxXsgrcj.html", fields{"xnm": "", "xqm": ""}, page(score)},
		}, []string{"2024-2025-1", `"percent":90`, `"score":"A"`}, false},
		{"invalid response", "grades", args{}, []teachingStep{
			{"POST /cjcx/cjcx_cxXsgrcj.html", nil, page(`{"xh":"hiddenFixture"}`)},
		}, []string{"无法识别"}, true},
		{"nonconsecutive semester", "grades", args{"semester": "2024-2026-3"}, nil, []string{"连续"}, true},
		{"zero page", "grades", args{"page": 0}, nil, []string{"页码"}, true},
		{"class list", "grade_details", args{"semester": "2024-2025-3"}, []teachingStep{classes}, []string{"一班", "二班"}, false},
		{"ambiguous class", "grade_details", args{"semester": "2024-2025-3", "courseCode": "CS01"}, []teachingStep{classes}, []string{"className"}, true},
		{"component score", "grade_details", args{"semester": "2024-2025-3", "courseCode": "CS01", "className": "一班"}, []teachingStep{classes,
			{"POST /cjcx/cjcx_cxXsXmcjList.html", fields{"jxb_id": "hiddenFixture-1"}, page(`{"xmblmc":"平时","xmcj":0}`)},
		}, []string{"一班", "平时", `"score":0`}, false},
		{"GPA", "gpa", gpa, []teachingStep{rules, defaults, calculate,
			{"POST /cjpmtj/gpapmtj_cxGpaxjfcxIndex.html", fields{"doType": "query", "kcfw": "hxkc"}, page(`{"gpa":"3.2","gpapm":"7/30","xjfpm":"6/30","kcfw":"核心课程","ms":"2","tj_id":"hiddenFixture","xm":"hiddenFixture"}`)},
			{"POST /cjpmtj/gpapmtj_cxTjmxView.html", fields{"tj_id": "hiddenFixture"}, page(score)},
		}, []string{"3.2", "7/30", "6/30", "核心课程", "CS01"}, false},
		{"no stale GPA", "gpa", gpa, []teachingStep{rules, defaults, {calculate.route, calculate.fields, `"暂时无法统计"`}}, []string{"未确认统计成功"}, true},
		{"reversed GPA range", "gpa", args{"startSemester": "2025-2026-1", "endSemester": "2024-2025-2"}, nil, []string{"起始学期"}, true},
		{"mismatched GPA scope", "gpa", gpa, []teachingStep{rules, defaults, calculate,
			{"POST /cjpmtj/gpapmtj_cxGpaxjfcxIndex.html", nil, page(`{"kcfw":"全部课程","ms":"1","tj_id":"hiddenFixture"}`)},
		}, []string{"所选范围"}, true},
		{"study progress", "study_progress", args{"module": 1}, []teachingStep{
			{"GET /xjyj/xsxyqk_ckXsXyxxHtmlView.html", nil, `<input id="xh_id" value="hiddenFixture-user">`},
			{"POST /xjyj/xsxyqk_ckXsXyxxHtmlView.html", fields{"xh_id": "hiddenFixture-user"}, `{"items":[{"level2":"<a href='#hiddenFixture'>类别</a>","level3":"选修","hdxf":"0","xfyqjd_id":"hiddenFixture-module"}]}`},
			{"POST /xjyj/xsxyqk_ckDynamicGridData.html", fields{"xh_id": "hiddenFixture-user", "xfyqjd_id": "hiddenFixture-module"}, `{"items":[{"kcmc":"数学","xdzt":"21"}]}`},
		}, []string{"类别", "选修", "状态码 21", `"earnedCredits":"0"`, `"requiredCredits":null`}, false},
		{"training", "training_plan", args{"cohort": "2024", "major": "计算机", "semester": "2025-2026-2"}, []teachingStep{majors,
			{"POST /jxzxjhgl/pyjhkcxxcx_cxPyjhkcxxIndex.html", fields{"njdm_id": "2024", "zyh_id": "hiddenFixture-a", "jyxdxnm": "2025", "jyxdxqm": "12"}, page(`{"njdm_id":"2024","kch":"CS01","kcmc":"算法"}`)},
		}, []string{"CS01", "算法"}, false},
		{"major ambiguity", "program_plans", args{"cohort": "2024", "major": "计算"}, []teachingStep{majors}, []string{"majorChoices", "计算机科学"}, false},
		{"list plans", "program_plans", args{"cohort": "2024"}, []teachingStep{programs}, []string{`"programId":"plan"`, "计划.pdf"}, false},
		{"download PDF", "download_plan", args{"cohort": "2024", "programId": "plan"}, []teachingStep{programs, download}, []string{"计划.pdf"}, false},
		{"unknown plan", "download_plan", args{"cohort": "2024", "programId": "unknown"}, []teachingStep{programs}, []string{"没有找到"}, true},
		{"invalid download", "download_plan", args{"cohort": "2024", "programId": "plan"}, []teachingStep{programs, {download.route, download.fields, "<html>hiddenFixture</html>"}}, []string{"PDF"}, true},
		{"equivalence", "course_equivalences", args{"course": "CS01"}, []teachingStep{
			{"POST /kcthgl/kcthxxwh_cxKcthjbxxIndex.html", fields{"kch": "CS01"}, page(`{"thkch":"CS01","thkcmc":"算法","tkkch":"CS02","tkkcmc":"数据结构","tybj":"0","ccgx":"双向"}`)},
		}, []string{"CS02", "双向", `"enabled":true`}, false},
		{"offerings", "offerings", args{"semester": "2025-2026-1", "department": "计算机", "course": "CS01", "generalEducation": false}, []teachingStep{
			{"GET /design/viewFunc_cxDesignFuncPageIndex.html", nil, `<select name="kkbm_id"><option value="hiddenFixture-dept">计算机学院</option></select>`},
			{"POST /design/funcData_cxFuncDataList.html", fields{"kcdm": "CS01", "xnm": "2025", "xqm": "3", "kkbm_id": "hiddenFixture-dept", "sftsk": "否"}, page(`{"kcdm":"CS01","kcmc":"算法","rkjs":"hiddenFixture|李老师","kcap":"<p>周一</p>"}`)},
		}, []string{"周一", "李老师"}, false},
		{"syllabi", "syllabi", args{"course": "CS01", "semester": "2025-2026-1"}, []teachingStep{
			{"POST /kckgl/kcdgwh_cxKcdgwhIndex.html", fields{"kch": "CS01", "xqm": "3"}, page(`{"kcdg_id":"outline","kch":"CS01","kcmc":"算法","kcfzrmc":"张老师(hiddenFixture)"}`)},
		}, []string{`"syllabusId":"outline"`, "张老师"}, false},
		{"syllabus detail", "syllabus", args{"syllabusId": "outline"}, []teachingStep{
			{"GET /kckgl/kcdgwh_ckKcdgxx.html", fields{"kcdg_id": "outline"}, `<input id="xnm" value="2026"><input id="xqm" value="3"><input id="kch_id" value="hiddenFixture"><input id="kcmc_cx" value="算法"><input id="khfs" value="&lt;p&gt;考试 60%&lt;/p&gt;">`},
			{"POST /kckgl/kcdgwh_cxJxnrjdxx.html", fields{"model.kch_id": "hiddenFixture", "model.xnm": "2026", "model.xqm": "3"}, `{"totalResult":0,"items":[{"zj":"一","jxnr":"<b>导论</b><script>hiddenFixture</script>"}]}`},
			{"POST /kckgl/kcdgwh_cxJckcxx.html", nil, `{"items":[{"jcmc":"课本","jczz":"作者"}]}`},
		}, []string{"考试 60%", "导论", "课本", "作者"}, false},
		{"invalid ID", "syllabus", args{"syllabusId": "X&x=1"}, nil, nil, true},
		{"progress", "teaching_progress", args{"courseCode": "CS01", "week": 6}, []teachingStep{
			{"POST /jxjcgl/jxjcwh_cxJxjdcxdcIndex.html", fields{"kch": "CS01", "zc": "6"}, page(`{"kch":"CS01","kcmc":"算法","rlztmc":"已发布"}`)},
		}, []string{"CS01", "已发布"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &core.Store{HomeDir: t.TempDir(), Keyring: &teachingKeyring{}}
			jar := core.NewCookieJar([]core.CookieRecord{{Name: "sid", Value: "hiddenFixture", Domain: "i.sjtu.edu.cn", Path: "/", Secure: true}})
			if err := store.SaveTeachingSession(t.Context(), jar); err != nil {
				t.Fatal(err)
			}
			mock := &teachingTransport{t, tc.steps}
			svc := services.NewClient(store)
			svc.HTTP = &http.Client{Transport: mock}
			c := testClient(t, svc)
			res, err := c.CallTool(t.Context(), &mcp.CallToolParams{Name: tc.tool, Arguments: tc.input})
			if err != nil {
				t.Fatal(err)
			}
			if len(mock.steps) != 0 {
				t.Errorf("unconsumed requests: %d", len(mock.steps))
			}
			data, err := json.Marshal(res.StructuredContent)
			if err != nil {
				t.Fatal(err)
			}
			text := res.Content[0].(*mcp.TextContent).Text
			if res.IsError != tc.fail || strings.Contains(text+string(data), "hiddenFixture") {
				t.Fatalf("unexpected result: %s, %s", text, data)
			}
			for _, want := range tc.want {
				if tc.fail && !strings.Contains(text, want) || !tc.fail && !strings.Contains(string(data), want) {
					t.Errorf("missing %s in result %s (%s)", want, data, text)
				}
			}
			if tc.tool == "download_plan" {
				dir, err := store.DownloadDir()
				if err != nil {
					t.Fatal(err)
				}
				files, err := os.ReadDir(dir)
				if err != nil {
					t.Fatal(err)
				}
				if tc.fail {
					if len(files) != 0 {
						t.Errorf("failed download left files: %v", files)
					}
					return
				}
				var saved struct{ Path string }
				if err := json.Unmarshal(data, &saved); err != nil {
					t.Fatal(err)
				}
				if len(files) != 1 || filepath.Dir(saved.Path) != dir {
					t.Fatalf("download outside expected directory: %s %v", saved.Path, files)
				}
				if got, err := os.ReadFile(saved.Path); err != nil || string(got) != download.body {
					t.Errorf("incorrect PDF: %q %v", got, err)
				}
			}
		})
	}
}

func TestTeachingToolErrors(t *testing.T) {
	checkToolErrors(t, []toolErrorCase{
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
		{"list_sjtu_free_periods", map[string]any{"date": "tomorrow"}, "login"},
		{"grades", map[string]any{}, "login"},
		{"study_progress", map[string]any{}, "login"},
		{"download_plan", map[string]any{"cohort": "2024", "programId": "plan"}, "login"},
	})
}
