package services

import (
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

const sampleCurriculumID = "4E34A4CBEA26FFC1E065F8163EE1DCCC"

func curriculumClient(t *testing.T, want, body string) *Client {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	site, _ := url.Parse(curriculumSite)
	jar.SetCookies(site, []*http.Cookie{{Name: "session", Value: "secret", Path: "/"}})
	return &Client{HTTP: &http.Client{Jar: jar, Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != curriculumSite+want || r.Method != "GET" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Fatalf("unexpected request %s", r.URL)
		}
		return jsonResp(200, body), nil
	})}}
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
