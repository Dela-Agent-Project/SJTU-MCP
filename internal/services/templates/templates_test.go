package templates

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/graduate"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/jwc"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

func TestTemplateSources(t *testing.T) {
	const campus = `<div class="content-area">
	<h1 id="_校徽与标志">校徽与标志</h1><h1 id="_PPT模板">PPT模板</h1>
	<a href="http://other.invalid/download">secret</a><p>secret</p>
	<h1 id="_WORD模板">WORD模板</h1><h1 id="_名片">名片</h1><h1 id="_more">secret</h1></div>`
	const thesis = `<div class="article-title"><h3>论文写作模板</h3><div class="article-otherBase">2024.07.01</div></div>
	<div class="mce-content-body"><a href="/storage/gs/web/cn/article/2024/07/11111111111111111111111111111111.zip">LaTeX 论文模板.zip</a>
	<a href="https://other.invalid/secret">secret</a></div>`
	project := `<div class="content-title"><h3>本科毕业设计（论文）材料</h3><i>2026-10-19</i></div><div class="v_news_content">secret</div>`
	for i := 1; i <= 16; i++ {
		project += fmt.Sprintf(`<a href="/system/_content/download.jsp?urltype=news.DownloadAttachUrl&amp;owner=10&amp;wbfileid=%032x">开题报告 %d（2025年）.doc</a>`, i, i)
	}
	site := campus
	calls := 0
	c := &Client{Public: shared.Public{Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != "GET" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Fatal(r.Method)
		}
		switch r.URL.String() {
		case "https://vi.sjtu.edu.cn/index.php/articles/bulletin/13":
			return servicetest.HTML(200, site), nil
		case graduate.Site + "/post/detail/Z3M2MjU":
			return servicetest.HTML(200, thesis), nil
		case jwc.Site + "/info/1041/129191.htm":
			return servicetest.HTML(200, project), nil
		default:
			t.Fatal(r.URL)
			return nil, nil
		}
	})}}
	for _, q := range []TemplatesQuery{{Category: "external"}, {Page: new(0)}, {Page: new(10001)}, {Query: "\n"}} {
		if _, _, err := c.SearchTemplates(t.Context(), q); !core.IsFailureCode(err, core.ErrUsage) || calls > 0 {
			t.Fatal(q, err)
		}
	}
	p, text, err := c.SearchTemplates(t.Context(), TemplatesQuery{Category: "community", Query: "ｂｅａｍｅｒ"})
	if err != nil || p.Total != 1 || calls != 0 || p.Items[0].URL != "https://github.com/sjtug/SJTUBeamer" || !strings.Contains(text, "社区") {
		t.Fatal(p, text, err)
	}
	p, text, err = c.SearchTemplates(t.Context(), TemplatesQuery{Category: "campus", Query: "ＰｐＴ 模版"})
	if err != nil || p.Total != 1 || calls != 1 || p.Items[0].URL != "https://vi.sjtu.edu.cn/index.php/articles/bulletin/13#_PPT%E6%A8%A1%E6%9D%BF" || strings.Contains(text, "secret") {
		t.Fatal(p, text, err)
	}
	p, text, err = c.SearchTemplates(t.Context(), TemplatesQuery{Category: "undergraduate", Query: "毕设 开题", Page: new(2)})
	if err != nil || calls != 2 || p.Total != 16 || len(p.Items) != 1 || p.NextPage != nil || !strings.Contains(text, "2026-10-19") || !strings.Contains(text, "16（2025年）.doc") || strings.Contains(text, "secret") {
		t.Fatal(p, text, err)
	}
	p, text, err = c.SearchTemplates(t.Context(), TemplatesQuery{Category: "graduate", Query: "硕士 LaTeX"})
	if err != nil || calls != 3 || p.Total != 1 || p.Items[0].Source != "研究生院" || strings.Contains(text, "secret") {
		t.Fatal(p, text, err)
	}
	p, text, err = c.SearchTemplates(t.Context(), TemplatesQuery{})
	if err != nil || calls != 6 || p.Total != 25 || p.NextPage == nil || *p.NextPage != 2 || len(p.Items) != 15 || strings.Contains(text, "secret") {
		t.Fatal(p, text, err)
	}
	for _, term := range []string{"PPT模板", "Word模板", "ＰＰＴ模版"} {
		if p, _, err := c.SearchTemplates(t.Context(), TemplatesQuery{Category: "campus", Query: term}); err != nil || p.Total != 1 {
			t.Fatal(term, p, err)
		}
	}
	site = strings.Replace(campus, "_校徽与标志", "_changed", 1)
	if _, _, err := c.SearchTemplates(t.Context(), TemplatesQuery{Category: "campus"}); !core.IsFailureCode(err, core.ErrResponse) {
		t.Fatal(err)
	}
	project = `<div class="content-title"><h3>其他</h3></div><div class="v_news_content">text</div>`
	if _, _, err := c.SearchTemplates(t.Context(), TemplatesQuery{Category: "undergraduate"}); !core.IsFailureCode(err, core.ErrResponse) {
		t.Fatal(err)
	}
}
