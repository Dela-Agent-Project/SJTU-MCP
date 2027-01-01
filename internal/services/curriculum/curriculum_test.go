package curriculum

import (
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

const sampleCurriculumID = "4E34A4CBEA26FFC1E065F8163EE1DCCC"

func curriculumClient(t *testing.T, want, body string) *Client {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	site, _ := url.Parse(curriculumSite)
	jar.SetCookies(site, []*http.Cookie{{Name: "session", Value: "secret", Path: "/"}})
	return &Client{Public: shared.NewPublic(&http.Client{Jar: jar, Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != curriculumSite+want || r.Method != "GET" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Fatalf("unexpected request %s", r.URL)
		}
		return servicetest.JSON(200, body), nil
	})}, nil)}
}

const sampleCurriculumRow = `<tr class="curriculum-plan-row" id="plan-4E34A4CBEA26FFC1E065F8163EE1DCCC">
<th><a href="/jwc/plans/view/4E34A4CBEA26FFC1E065F8163EE1DCCC/?list_keyword=secret"><span class="curriculum-plan-title">计算机科学与技术</span>→</a></th>
<td>专业代码 <span class="curriculum-code-chip">080901</span></td>
<td class="curriculum-plan-college">计算机学院</td>
<td><span class="curriculum-grade-chip">2026级</span></td>
<td class="curriculum-plan-credits">要求学分 <strong>150.50</strong></td></tr>`

func curriculumListSample(total int, rows string, page int) string {
	box := `<table class="curriculum-plan-list"><tbody>` + rows + `</tbody></table>`
	if total == 0 {
		box = `<div class="curriculum-empty">没有找到符合条件的培养计划</div>`
	}
	if total > 24 {
		box += fmt.Sprintf(`<nav class="curriculum-pagination"><span aria-current="page">%d</span></nav>`, page)
	}
	return fmt.Sprintf(`<header>secret</header><select id="plan-grade"><option selected value="2026">2026级</option></select>
	<input id="plan-keyword" value="A&amp;B"><section class="curriculum-results-card"><div class="curriculum-results-heading"><h2>主修培养计划 · 2026级 <span>%d 个计划</span></h2></div>%s</section>`, total, box)
}

func TestPublicCurriculumAllCohorts(t *testing.T) {
	first := sampleCurriculumRow
	second := strings.NewReplacer(sampleCurriculumID, "3EE6490781C44C41E065F8163EE1DCCC", "2026级", "2025级").Replace(first)
	body := strings.NewReplacer(`selected value="2026"`, `selected value="all"`, "A&amp;B", "").Replace(curriculumListSample(2, first+second, 1))
	c := curriculumClient(t, "?grade=all&keyword=&page=1", body)
	out, _, err := c.ListCurricula(t.Context(), CurriculaQuery{})
	if err != nil || out.Cohort != "all" || len(out.Items) != 2 || out.Items[0].Cohort != "2026" || out.Items[1].Cohort != "2025" {
		t.Fatalf("%+v %v", out, err)
	}
	c = curriculumClient(t, "?grade=all&keyword=&page=1", strings.Replace(body, `selected value="all"`, `selected value="2026"`, 1))
	if out, _, err := c.ListCurricula(t.Context(), CurriculaQuery{}); err == nil || out != nil {
		t.Fatal("incorrect selected cohort was accepted")
	}
}

func TestPublicCurriculumDirectory(t *testing.T) {
	query := CurriculaQuery{Cohort: "2026", Query: " A&B "}
	target := "?grade=2026&keyword=A%26B&page="
	one := curriculumListSample(1, sampleCurriculumRow, 1)
	c := curriculumClient(t, target+"1", one)
	out, text, err := c.ListCurricula(t.Context(), query)
	if err != nil || out.Total != 1 || out.NextPage != nil || len(out.Items) != 1 || out.Items[0].MajorCode != "080901" || out.Items[0].RequiredCredits != "150.50" || out.Items[0].URL != curriculumSite+"view/"+sampleCurriculumID+"/" || strings.Contains(text, "secret") {
		t.Fatalf("%+v %q %v", out, text, err)
	}
	rows := ""
	for i := 1; i <= 24; i++ {
		rows += strings.ReplaceAll(sampleCurriculumRow, sampleCurriculumID, fmt.Sprintf("%032X", i))
	}
	c = curriculumClient(t, target+"1", curriculumListSample(25, rows, 1))
	if out, _, err := c.ListCurricula(t.Context(), query); err != nil || len(out.Items) != 24 || out.NextPage == nil || *out.NextPage != 2 {
		t.Fatalf("%+v %v", out, err)
	}
	query.Page = new(2)
	c = curriculumClient(t, target+"2", curriculumListSample(25, sampleCurriculumRow, 2))
	if out, _, err := c.ListCurricula(t.Context(), query); err != nil || out.NextPage != nil || len(out.Items) != 1 {
		t.Fatalf("%+v %v", out, err)
	}
	query.Page = nil
	c = curriculumClient(t, target+"1", curriculumListSample(0, "", 1))
	if out, _, err := c.ListCurricula(t.Context(), query); err != nil || out.Total != 0 || out.Items == nil {
		t.Fatalf("%+v %v", out, err)
	}
	for _, body := range []string{
		"<form>login secret</form>",
		strings.Replace(one, "/jwc/plans/", "https://untrusted.invalid/", 1),
		strings.Replace(one, "A&amp;B", "", 1),
		strings.Replace(one, "2026级</span>", "2025级</span>", 1),
		strings.Replace(one, "150.50", "N/A", 1),
		curriculumListSample(2, sampleCurriculumRow+sampleCurriculumRow, 1),
		curriculumListSample(25, rows, 2),
		curriculumListSample(2, sampleCurriculumRow, 1),
	} {
		c = curriculumClient(t, target+"1", body)
		if out, text, err := c.ListCurricula(t.Context(), query); err == nil || text != "" || out != nil || strings.Contains(err.Error(), "secret") {
			t.Fatalf("%+v %q %v", out, text, err)
		}
	}
	query.Page = new(3)
	c = curriculumClient(t, target+"3", curriculumListSample(25, sampleCurriculumRow, 2))
	if out, _, err := c.ListCurricula(t.Context(), query); err == nil || out != nil || core.SafeFailure(err).Code != core.ErrNotFound {
		t.Fatalf("%+v %v", out, err)
	}
}

const curriculumTableHead = `<div><table class="curriculum-table"><thead><tr><th>课程代码</th><th>课程名称</th><th>学分</th><th>学时</th><th>建议修读</th><th>备注</th></tr></thead><tbody>`

func curriculumDetailSample() string {
	row := `<tr data-course-row><td>CS0501</td><th>数据结构</th><td>3</td><td>48</td><td>第1学年 春季</td><td>任选一门</td></tr>`
	placeholder := `<tr data-course-row><td>HIS</td><th>名称未维护</th><td>—</td><td>—</td><td>—</td><td>—</td></tr>`
	return `<input name="next" value="/jwc/plans/view/` + sampleCurriculumID + `/"><div class="curriculum-detail">
	<header><div class="curriculum-meta"><span>计算机学院</span><span>2026级</span><span>专业代码 080901</span></div><h1>计算机科学与技术</h1></header>
	<div class="curriculum-metrics"><div><span>要求总学分</span><strong>150</strong></div><div><span>课程模块</span><strong>2</strong></div>
	<div><span>计划课程条目</span><strong>16</strong></div><div><span>关联课程组</span><strong>1</strong></div></div>
	<div class="curriculum-modules"><section data-module-name="通识">
	<header class="curriculum-module-heading"><h2>通识</h2><div class="curriculum-module-credits">最低 <strong>20</strong> 学分</div></header>
	<p class="curriculum-remarks curriculum-module-remarks">跨模块要求</p>
	<details class="curriculum-course-group" data-group-name="人文学科（2022）"><summary><span class="curriculum-group-summary-left">人文学科（2022）<span>1 门可选课程</span></span></summary>
	<p class="curriculum-remarks curriculum-module-remarks">仅适用该组</p>` + curriculumTableHead + placeholder + `</tbody></table></div></details></section>
	<section data-module-name="通识 计算机类"><header class="curriculum-module-heading"><p class="curriculum-module-path">通识</p><h2>计算机类</h2>
	<span class="curriculum-nature-badge">限选</span><div class="curriculum-module-credits">最低 <strong>3.50</strong> 学分</div></header>` + curriculumTableHead + strings.Repeat(row, 16) + `</tbody></table></div></section></div></div><footer>secret</footer>`
}

func TestCurriculumModulesAndChoices(t *testing.T) {
	q := CurriculumQuery{ID: sampleCurriculumID}
	target := "view/" + q.ID + "/"
	client := curriculumClient(t, target, curriculumDetailSample())
	d, text, err := client.GetCurriculum(t.Context(), q)
	if err != nil || len(d.Modules) != 2 || d.PlanEntries != 16 || d.GroupCount != 1 || d.GroupChoices != 1 || d.Plan.MajorCode != "080901" ||
		d.Modules[0].Remarks != "跨模块要求" || d.Modules[0].Groups[0].Remarks != "仅适用该组" || d.Modules[1].MinimumCredits != "3.50" || d.Modules[1].Path != "通识 / 计算机类" || strings.Contains(text, "secret") {
		t.Fatalf("%+v %s %v", d, text, err)
	}
	cq := CurriculumCoursesQuery{CurriculumQuery: q, Query: "ＣＳ０５０１ 春季"}
	rows, text, err := client.ListCurriculumCourses(t.Context(), cq)
	if err != nil || rows.Total != 16 || len(rows.Items) != 15 || rows.NextPage == nil || *rows.NextPage != 2 || rows.Items[0].Nature != "限选" || rows.Items[0].Hours != "48" || !strings.Contains(text, "任选一门") {
		t.Fatalf("%+v %v", rows, err)
	}
	cq.Page = new(2)
	rows, _, err = client.ListCurriculumCourses(t.Context(), cq)
	if err != nil || len(rows.Items) != 1 || rows.NextPage != nil || rows.Items[0].Credits != "3" {
		t.Fatalf("%+v %v", rows, err)
	}
	rows, text, err = client.ListCurriculumCourses(t.Context(), CurriculumCoursesQuery{CurriculumQuery: q, Scope: "group", Query: "人文 2022"})
	if err != nil || rows.Total != 1 || rows.Items[0].Credits != "" || rows.Items[0].Hours != "" || rows.Items[0].Group != "人文学科（2022）" || strings.Count(text, " 学分") != 1 || !strings.Contains(text, "要求 150 学分") {
		t.Fatalf("%s %v", text, err)
	}
	all := CurriculumCoursesQuery{CurriculumQuery: q, Scope: "all"}
	rows, _, err = client.ListCurriculumCourses(t.Context(), all)
	if err != nil || rows.Total != 17 || len(rows.Items) != 15 || rows.Items[0].Scope != "group" || rows.Items[1].Scope != "plan" || rows.NextPage == nil || *rows.NextPage != 2 {
		t.Fatalf("%+v %v", rows, err)
	}
	all.Page = new(2)
	rows, _, err = client.ListCurriculumCourses(t.Context(), all)
	if err != nil || len(rows.Items) != 2 || rows.NextPage != nil || rows.Items[0].Scope != "plan" {
		t.Fatalf("%+v %v", rows, err)
	}
	all.Page = new(3)
	rows, text, err = client.ListCurriculumCourses(t.Context(), all)
	if err != nil || len(rows.Items) != 0 || rows.Total != 17 || !strings.Contains(text, "页码超出范围") {
		t.Fatalf("%+v %s %v", rows, text, err)
	}
	for _, change := range [][2]string{
		{sampleCurriculumID, "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"},
		{"<strong>16</strong>", "<strong>17</strong>"},
		{"1 门可选课程", "2 门可选课程"},
		{"<th>学分</th><th>学时</th>", "<th>学时</th><th>学分</th>"},
		{"<td>48</td>", ""},
		{"课程模块", "未知栏目"},
	} {
		body := strings.Replace(curriculumDetailSample(), change[0], change[1], 1)
		c := curriculumClient(t, target, body)
		if out, text, err := c.GetCurriculum(t.Context(), q); err == nil || out != nil || text != "" || core.SafeFailure(err).Code != core.ErrResponse {
			t.Fatalf("%v unexpectedly accepted", change)
		}
	}
}

func TestMinorDirectory(t *testing.T) {
	const years = `{"grades":["2020","2025","2024"]}`
	const data = `{"grade":"2025","minors":[{"code":"FX008","name":"数学与应用数学-辅修"},{"code":"FX073","name":"计算机科学与技术-辅修","url":"https://other.example/secret"}]}`
	create := func(list string) *Client {
		c := curriculumClient(t, "api/minors/available_grades/", years)
		transport := c.Transport
		c.Transport = servicetest.Transport(func(r *http.Request) (*http.Response, error) {
			if r.Header.Get("Accept") != "application/json" {
				t.Fatal("missing JSON accept header")
			}
			if r.URL.String() == curriculumSite+"api/minors/grade/2025/" {
				if r.Method != "GET" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
					t.Fatal("private request")
				}
				return servicetest.JSON(200, list), nil
			}
			return transport.RoundTrip(r)
		})
		return c
	}
	c := create(data)
	out, text, err := c.ListMinors(t.Context(), MinorsQuery{Query: "ｆｘ０７３"})
	if err != nil || out.Cohort != "2025" || strings.Join(out.AvailableCohorts, ",") != "2025,2024,2020" || len(out.Items) != 1 || out.Items[0].URL != curriculumSite+"minors/FX073/?grade=2025" || !strings.Contains(text, "计算机") || strings.Contains(text, "secret") {
		t.Fatalf("%+v %s %v", out, text, err)
	}
	out, _, err = c.ListMinors(t.Context(), MinorsQuery{Cohort: "2025", Query: "法学"})
	if err != nil || out.Items == nil || len(out.Items) != 0 {
		t.Fatalf("%+v %v", out, err)
	}
	onlyYears := curriculumClient(t, "api/minors/available_grades/", years)
	out, text, err = onlyYears.ListMinors(t.Context(), MinorsQuery{Cohort: "2026"})
	if err != nil || out.Cohort != "2026" || len(out.Items) != 0 || !strings.Contains(text, "尚未列出") || !strings.Contains(text, "2025") {
		t.Fatalf("%+v %s %v", out, text, err)
	}
	for _, body := range []string{`{"grades":[]}`, `{"grades":["2025","2025"]}`, `{"grades":["../me"]}`, `<html>login</html>`} {
		c := curriculumClient(t, "api/minors/available_grades/", body)
		if _, _, err := c.ListMinors(t.Context(), MinorsQuery{}); err == nil || core.SafeFailure(err).Code != core.ErrResponse {
			t.Fatal(body)
		}
	}
	for _, body := range []string{strings.Replace(data, "2025", "2024", 1), strings.Replace(data, "FX073", "FX008", 1), strings.Replace(data, "FX008", "../me", 1), `{"grade":"2025"}`} {
		if _, _, err := create(body).ListMinors(t.Context(), MinorsQuery{}); err == nil || core.SafeFailure(err).Code != core.ErrResponse {
			t.Fatal(body)
		}
	}
}

func TestMinorCurriculum(t *testing.T) {
	const sample = `<h1 class="mpd-title">2025级 计算机科学与技术-辅修 辅修培养计划（FX073）</h1>
	<table class="mpd-table"><thead><tr><th>课程代码</th><th>课程名称</th><th>学分</th><th>课程性质</th></tr></thead><tbody>
	<tr class="mpd-group-title"><td colspan="4"><span class="mpd-group-name">1. 专业基础课程</span><span class="mpd-group-req">要求最低学分：6 学分</span></td></tr>
	<tr><td>CS0501</td><td>数据结构</td><td>3.0</td><td>限选</td></tr>
	<tr class="mpd-group-title"><td colspan="4"><span class="mpd-group-name">2. 实践</span></td></tr>
	<tr><td>CS0502</td><td>实践</td><td>—</td><td></td></tr>
	</tbody></table>`
	const target = "minors/FX073/?grade=2025"
	q := MinorQuery{Code: "FX073", Cohort: "2025"}
	out, text, err := curriculumClient(t, target, sample).GetMinorCurriculum(t.Context(), q)
	if err != nil || out.Minor.Name != "计算机科学与技术-辅修" || len(out.Groups) != 2 || out.Groups[0].Requirement != "要求最低学分：6 学分" || len(out.Groups[0].Courses) != 1 || out.Groups[0].Courses[0].Nature != "限选" || out.Groups[1].Requirement != "" || out.Groups[1].Courses[0].Credits != "" || !strings.Contains(text, "3.0 学分") {
		t.Fatalf("%+v %s %v", out, text, err)
	}
	for _, change := range [][2]string{{"2025级", "2020级"}, {"FX073", "FX004"}, {"课程性质", "课程学时"}, {"<td>3.0</td>", "<td>三</td>"}, {"mpd-group-title", "missing"}, {"</tbody>", "</tbody><tbody><tr><td>extra</td></tr></tbody>"}, {"<tr><td>CS0502</td><td>实践</td><td>—</td><td></td></tr>", ""}} {
		body := strings.Replace(sample, change[0], change[1], 1)
		if out, text, err := curriculumClient(t, target, body).GetMinorCurriculum(t.Context(), q); err == nil || out != nil || text != "" || core.SafeFailure(err).Code != core.ErrResponse {
			t.Fatal(change)
		}
	}
}
