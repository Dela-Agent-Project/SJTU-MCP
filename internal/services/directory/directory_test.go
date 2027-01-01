package directory

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

func TestDirectorySearchNFKC(t *testing.T) {
	for _, q := range []string{"作业", " CaNvAs ", "Ｃａｎｖａｓ 作业"} {
		res := SearchDirectory(q)
		if len(res) != 1 || res[0].URL != "https://oc.sjtu.edu.cn/" {
			t.Fatalf("SearchDirectory(%q) = %+v", q, res)
		}
	}
	for query, want := range map[string]string{
		"图书馆 查书":      "图书馆馆藏检索",
		"传承交大":        "传承 · 交大",
		"传承·交大":       "传承 · 交大",
		"交大ＶＰＮ":       "交大 VPN 指南",
		"交大latex":     "交大 LaTeX",
		"学生社区 传承":     "传承 · 交大",
		"软件与网络 Ｓｌｕｒｍ": "超算平台用户手册",
		"辅修 主修":       "本科培养计划",
		"第二课堂":        "校园活动平台",
		"Ｏｖｅｒｌｅａｆ":    "交大 LaTeX",
	} {
		if res := SearchDirectory(query); len(res) != 1 || res[0].Name != want || res[0].Category == "" {
			t.Fatalf("SearchDirectory(%q) = %+v", query, res)
		}
	}
	if res := SearchDirectory("查书 交大邮箱"); res == nil || len(res) != 0 {
		t.Fatalf("unrelated terms matched %+v", res)
	}
}

func TestDirectoryCategoriesAndLinks(t *testing.T) {
	all := SearchDirectory("")
	groups := map[string]bool{}
	links := map[string]bool{}
	display := shared.FormatDirectory(all)
	for _, site := range all {
		u, err := url.Parse(site.URL)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.Port() != "" || u.User != nil || links[site.URL] || site.Category == "" || site.Name == "" || !IsDirectoryURL(site.URL) {
			t.Fatalf("invalid or duplicate site %+v", site)
		}
		groups[site.Category] = true
		links[site.URL] = true
		if strings.Count(display, "【"+site.Category+"】") != 1 || IsDirectoryURL(site.URL+"#other") {
			t.Fatalf("unexpected grouping or URL handling for %s", site.Name)
		}
	}
	if len(all) != 50 || len(groups) != 7 {
		t.Fatalf("%d sites, %d categories", len(all), len(groups))
	}
	attachments := []shared.DirectoryEntry{{Name: "图一", URL: "a"}, {Name: "图二", URL: "b"}}
	if s := shared.FormatDirectory(attachments); s != "图一  a\n图二  b" {
		t.Fatalf("attachment output changed %s", s)
	}
	if b, err := json.Marshal(attachments); err != nil || strings.Contains(string(b), "category") {
		t.Fatal("attachment JSON changed")
	}
}
