package news

import (
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

func TestUniversityInfo(t *testing.T) {
	c := &Client{Public: shared.Public{}}
	c.Transport = servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Fatal(r.URL)
		}
		switch r.URL.String() {
		case mainSite + "/xxjj/index.html":
			return servicetest.HTML(200, `<h3 class="page-title">学校简介</h3><div class="Article_content no-padding-top"><p>南洋公学</p><script>secret</script></div>`), nil
		case "https://gk.sjtu.edu.cn/Data/List/bxdd":
			return servicetest.HTML(200, `<p>secret</p><p><strong>闵行校区</strong><br>地址：东川路800号<br>邮编：200240<br>总机：86-21-54740000</p><p>徐汇校区<br>地址：华山路1954号<br>邮编：200230</p>`), nil
		default:
			t.Fatal(r.URL)
			return nil, nil
		}
	})
	for section, term := range map[string]string{"overview": "南洋公学", "contacts": "54740000"} {
		p, text, err := c.UniversityInfo(t.Context(), UniversityQuery{Section: section})
		if err != nil || !strings.Contains(p.Body, term) || strings.Contains(text, "secret") || !strings.Contains(text, p.URL) || section == "contacts" && !strings.Contains(text, "200230") {
			t.Fatal(p, text, err)
		}
	}
	if _, _, err := c.UniversityInfo(t.Context(), UniversityQuery{Section: "https://example.com"}); !core.IsFailureCode(err, core.ErrUsage) {
		t.Fatal(err)
	}
	c.Transport = servicetest.Transport(func(*http.Request) (*http.Response, error) { return servicetest.HTML(200, "<p>请登录</p>"), nil })
	for _, s := range []string{"contacts", "overview"} {
		if _, _, err := c.UniversityInfo(t.Context(), UniversityQuery{Section: s}); !core.IsFailureCode(err, core.ErrResponse) {
			t.Fatal(err)
		}
	}
}
