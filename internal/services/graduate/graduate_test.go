package graduate

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

func TestGraduateFormsSearch(t *testing.T) {
	const open = `<div class="mce-content-body"><h3>学籍管理</h3><div class="download-list">`
	const row = `<a href="/storage/gs/web/file/2023/04/%032x.doc" download><div class="title">表 %d.doc</div></a>`
	const path = "/storage/gs/web/cn/file/2025/10/0123456789abcdef0123456789abcdef.docx"
	const last = `<a download="意见表.docx" href="` + path + `"><div class="title">ＡＢＣ 复查.docx</div></a>`
	const bad = `<a href="https://other.invalid` + path + `" download><div class="title">secret.docx</div></a>
	<a href="` + path + `?token=secret" download><div class="title">secret.docx</div></a>
	<a hidden href="` + path + `" download><div class="title">secret.docx</div></a>
	<a download href="/storage/gs/web/file/2023/04/0123456789abcdef0123456789abcdef.exe"><div class="title">secret.exe</div></a>`
	payload := open
	for i := 1; i <= 15; i++ {
		payload += fmt.Sprintf(row, i, i)
	}
	payload += `</div><h3>培养过程管理</h3><div class="download-list">` + bad + last + last + `</div></div>`
	var paths []string
	c := &Client{Public: shared.Public{Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.URL.Scheme != "https" || r.URL.Host != "www.gs.sjtu.edu.cn" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" || r.URL.RawQuery != "" {
			t.Fatal(r.URL)
		}
		paths = append(paths, r.URL.Path)
		if r.URL.Path == "/xzzx/pygl" {
			return servicetest.HTML(200, payload), nil
		}
		return servicetest.HTML(200, open+fmt.Sprintf(row, len(paths)+16, 1)+`</div></div>`), nil
	})}}
	for _, q := range []GraduateFormsQuery{{Category: "career"}, {Category: "/xzzx/pygl"}, {Query: " "}, {Page: new(0)}, {Page: new(10001)}} {
		if _, _, err := c.SearchGraduateForms(t.Context(), q); !core.IsFailureCode(err, core.ErrUsage) || len(paths) != 0 {
			t.Fatal(q, err, paths)
		}
	}
	p, _, err := c.SearchGraduateForms(t.Context(), GraduateFormsQuery{})
	if err != nil || p.Total != 19 || len(p.Items) != 15 || p.NextPage == nil || *p.NextPage != 2 || strings.Join(paths, ",") != "/xzzx/pygl,/xzzx/xwxk,/xzzx/gjjl,/xzzx/qt" {
		t.Fatal(p, err, paths)
	}
	p, text, err := c.SearchGraduateForms(t.Context(), GraduateFormsQuery{Category: "training", Page: new(2)})
	if err != nil || p.Total != 16 || len(p.Items) != 1 || p.NextPage != nil || p.Items[0].URL != Site+path || !strings.Contains(text, "培养过程管理") || strings.Contains(text, "secret") || len(paths) != 5 {
		t.Fatal(p, text, err)
	}
	p, _, err = c.SearchGraduateForms(t.Context(), GraduateFormsQuery{Query: "复查 abc 培养管理"})
	if err != nil || p.Total != 1 || p.Items[0].URL != Site+path {
		t.Fatal(p, err)
	}
	for _, html := range []string{"", open + bad, open + strings.Replace(last, "复查.docx", "复查.pdf", 1), strings.Replace(open, "<h3>学籍管理</h3>", "", 1) + last,
		`<div hidden>` + open + last, open + strings.Replace(last, `<div class="title">`, `<div hidden><div class="title">`, 1)} {
		payload = html
		if p, _, err := c.SearchGraduateForms(t.Context(), GraduateFormsQuery{}); p != nil || !core.IsFailureCode(err, core.ErrResponse) {
			t.Fatal(p, err)
		}
	}
}

func TestGraduateNoticesMatchWebsitePages(t *testing.T) {
	const rows = `<div class="announcement-list">
	<a href="/post/detail/Z3M0Nw==" class="announcement-item has-hover"><div class="day">01.07</div><div class="month">2026</div><div class="title">AI 选课</div></a>
	<a class="announcement-item" href="https://other.invalid/post/detail/Z3MzODU5?token=secret"><div class="title">AI 外链</div></a></div>`
	const pager = `<script>var total = '5';
	var page = '2'; var limit = '2';</script>`
	payload := rows + pager
	calls := 0
	c := &Client{Public: shared.Public{Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != "GET" || r.URL.String() != Site+"/announcement/train?page=2&current_label=announcement" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Fatal("unexpected request", r.URL)
		}
		return servicetest.HTML(200, payload), nil
	})}}
	q := GraduateQuery{Category: "training", Query: "ＡＩ", Page: 2}
	out, text, err := c.GraduateNotices(t.Context(), q)
	if err != nil || len(out.Items) != 1 || out.Items[0].ID != "Z3M0Nw==" || out.Items[0].Date != "2026-01-07" || out.NextPage == nil || *out.NextPage != 3 || !strings.Contains(text, "AI 选课") || strings.Contains(text, "secret") {
		t.Fatal(out, text, err)
	}
	q.Query = "没有匹配"
	out, _, err = c.GraduateNotices(t.Context(), q)
	if err != nil || len(out.Items) != 0 || out.NextPage == nil {
		t.Fatal(out, err)
	}
	q.Category = "private"
	if _, _, err := c.GraduateNotices(t.Context(), q); !core.IsFailureCode(err, core.ErrUsage) || calls != 2 {
		t.Fatal(err, calls)
	}
	q.Category = "training"
	for _, tc := range []struct {
		body string
		code core.FailureCode
	}{
		{rows, core.ErrPagination},
		{rows + strings.Replace(pager, "page = '2'", "page = '1'", 1), core.ErrPagination},
		{rows + strings.Replace(pager, "total = '5'", "total = '2'", 1), core.ErrNotFound},
		{strings.Replace(rows, "01.07", "02.30", 1) + pager, core.ErrResponse},
		{strings.Replace(rows, "Z3M0Nw==", "../private", 1) + pager, core.ErrResponse},
		{`<div class="announcement-list"></div>` + pager, core.ErrResponse},
	} {
		payload = tc.body
		if got, _, err := c.GraduateNotices(t.Context(), q); got != nil || !core.IsFailureCode(err, tc.code) {
			t.Fatal(got, err, tc.code)
		}
	}
}

func TestGraduateNoticeTableAndFiles(t *testing.T) {
	const pdf = "https://contribute.sjtu.edu.cn/storage/post/2026/12/11111111111111111111111111111111.pdf"
	const head = `<div class="article-title"><h3>期末安排</h3><div class="article-otherBase">2026.12.03</div></div>`
	const table = `<table><tbody><tr><th>考试</th><th>周一</th><th>周二</th></tr>
	<tr><td><p>下午</p><p>13:10</p></td><td>&nbsp;</td><td>MATH6009</td></tr></tbody></table>`
	const links = `<div hidden><span><a href="` + pdf + `">secret</a></span></div>
	<a href="` + pdf + `">考试.pdf</a><a href="` + pdf + `">重复</a><a href="` + pdf + `?key=secret">非公开地址</a><a href="https://other.invalid/secret">外部</a>`
	payload := head + `<div class="mce-content-body"><script>secret</script>` + table + links + `</div>`
	calls := 0
	c := &Client{Public: shared.Public{Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.String() != Site+"/post/detail/Z3M0Nw==" {
			t.Fatal(r.URL)
		}
		return servicetest.HTML(200, payload), nil
	})}}
	for _, id := range []string{"", "/post/detail/Z3M0Nw==", "Z3MzODYy/../home", "Z3MzODYy?foo", "https://other.invalid"} {
		if _, _, err := c.ReadGraduateNotice(t.Context(), GraduateReadQuery{id}); !core.IsFailureCode(err, core.ErrUsage) || calls != 0 {
			t.Fatal(id, err)
		}
	}
	q := GraduateReadQuery{"Z3M0Nw=="}
	out, text, err := c.ReadGraduateNotice(t.Context(), q)
	if err != nil || calls != 1 || out.Title != "期末安排" || out.Date != "2026-12-03" || len(out.Attachments) != 1 || out.Attachments[0].URL != pdf || !strings.Contains(text, "下午 13:10 ｜ （空） ｜ MATH6009") || strings.Contains(text, "secret") {
		t.Fatal(out, text, err)
	}
	payload = strings.Replace(payload, "<th>", "<th colspan=2>", 1)
	if _, text, err := c.ReadGraduateNotice(t.Context(), q); err != nil || !strings.Contains(text, "查看原表") || strings.Contains(text, "MATH6009") {
		t.Fatal(text, err)
	}
	const zip = "/storage/gs/web/cn/article/2024/07/0123456789abcdef0123456789abcdef.zip"
	payload = head + `<div class="mce-content-body"><a href="` + zip + `">论文模板.zip</a><a href="` + zip + `?secret">外链</a></div>`
	if out, text, err := c.ReadGraduateNotice(t.Context(), q); err != nil || len(out.Attachments) != 1 || out.Attachments[0].URL != Site+zip || strings.Contains(text, "secret") {
		t.Fatal(out, text, err)
	}
	payload = head + `<div class="mce-content-body"><img src="/secret"></div>`
	if _, text, err := c.ReadGraduateNotice(t.Context(), q); err != nil || !strings.Contains(text, "图片") || strings.Contains(text, "secret") {
		t.Fatal(text, err)
	}
	payload = head
	if _, _, err := c.ReadGraduateNotice(t.Context(), q); !core.IsFailureCode(err, core.ErrResponse) {
		t.Fatal(err)
	}
}
