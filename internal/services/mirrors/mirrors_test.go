package mirrors

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

func TestSearchMirrors(t *testing.T) {
	const syncList = `{"repos":[
		{"name":"pypi/web/simple","server":"FTP","State":"idle","Idle":true,"Result":false,"LastFinished":"2026-04-06T23:37:35Z","LastAttemptFinished":"2026-04-07T00:08:03Z"},
		{"name":"git/brew.git","server":"Siyuan","State":"running","Idle":false,"Result":true},
		{"name":"crates.io","server":"Zhiyuan","State":"idle","Idle":true,"Result":true},
		{"name":"rust-static","server":"FTP","State":"retrying","Idle":true,"Result":false},
		{"name":"test","server":"FTP","State":"unavailable","Idle":true,"Result":false}]}`
	const docs = `<a class="docs-link" href="https://help.mirrors.cernet.edu.cn/pypi/?mirror=SJTU-FTP"><span class="docs-link-name">pypi/web/simple</span></a>
	<a class="docs-link" href="/docs/npm-registry"><span class="docs-link-name">npm-registry</span></a>
	<a class="docs-link" href="/docs/../unsafe"><span class="docs-link-name">../unsafe</span></a>
	<a class="docs-link" href="https://help.mirrors.cernet.edu.cn/evil/?mirror=SJTU-FTP&amp;token=marker"><span class="docs-link-name">test</span></a>
	<a class="docs-link" href="https://untrusted.invalid"><span class="docs-link-name">git/brew.git</span></a>`
	calls := 0
	c := &Client{Public: shared.Public{Transport: servicetest.Transport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Method != "GET" || req.Header.Get("Cookie") != "" || req.Header.Get("Authorization") != "" {
			t.Fatal(req)
		}
		switch req.URL.String() {
		case "https://mirror.sjtu.edu.cn/api/lug-summary.json":
			if req.Header.Get("Accept") != "application/json" {
				t.Fatal(req.Header)
			}
			return servicetest.HTML(200, syncList), nil
		case "https://mirror.sjtu.edu.cn/docs":
			return servicetest.HTML(200, docs+docs), nil
		default:
			t.Fatal(req.URL)
			return nil, nil
		}
	})}}
	if _, _, err := c.SearchMirrors(t.Context(), MirrorsQuery{Page: -1}); !core.IsFailureCode(err, core.ErrUsage) || calls != 0 {
		t.Fatal(err, calls)
	}
	p, text, err := c.SearchMirrors(t.Context(), MirrorsQuery{})
	if err != nil || p.Total != 6 || len(p.Items) != 6 || p.NextPage != nil || strings.Contains(text, "unsafe") || strings.Contains(text, "marker") || strings.Contains(text, "untrusted") {
		t.Fatal(p, text, err)
	}
	for i, status := range []string{"同步成功", "正在同步", "无同步记录", "同步失败", "等待重试", "状态未知"} {
		if p.Items[i].Status != status {
			t.Fatal(p.Items[i])
		}
	}
	if p.Items[2].HelpURL != mirrorSite+"/docs/npm-registry" || p.Items[2].URL != "" || p.Items[1].HelpURL != "" || p.Items[5].HelpURL != "" {
		t.Fatal(p)
	}
	p, text, err = c.SearchMirrors(t.Context(), MirrorsQuery{Query: " ＰｉＰ "})
	if err != nil || p.Total != 1 || p.Items[0].URL != "https://ftp.sjtu.edu.cn/pypi/web/simple" || p.Items[0].HelpURL != "https://help.mirrors.cernet.edu.cn/pypi/?mirror=SJTU-FTP" || !strings.Contains(text, "上次成功  2026/04/07 07:37") || !strings.Contains(text, "上次尝试结束  2026/04/07 08:08") {
		t.Fatal(p, text, err)
	}
}

func TestMirrorsPageWithoutDocs(t *testing.T) {
	var rows []string
	for i := 0; i < 16; i++ {
		rows = append(rows, fmt.Sprintf(`{"name":"repo%02d","server":"FTP","State":"idle"}`, i))
	}
	body := `{"repos":[` + strings.Join(rows, ",") + `]}`
	c := &Client{Public: shared.Public{Transport: servicetest.Transport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path == "/docs" {
			return servicetest.HTML(503, ""), nil
		}
		return servicetest.HTML(200, body), nil
	})}}
	p, text, err := c.SearchMirrors(t.Context(), MirrorsQuery{})
	if err != nil || p.Total != 16 || p.NextPage == nil || *p.NextPage != 2 || len(p.Items) != 15 || !strings.Contains(text, "仅列出同步目录") {
		t.Fatal(p, text, err)
	}
	p, _, err = c.SearchMirrors(t.Context(), MirrorsQuery{Page: 2})
	if err != nil || p.NextPage != nil || len(p.Items) != 1 || p.Items[0].Name != "repo15" || p.Items[0].Status != "状态未知" {
		t.Fatal(p, err)
	}
	for _, bad := range []string{`{}`, `{"repos":[]}`, strings.Replace(body, "repo00", "a/../b", 1), strings.Replace(body, "repo00", "repo01", 1), strings.Replace(body, "FTP", "untrusted", 1)} {
		body = bad
		if _, _, err = c.SearchMirrors(t.Context(), MirrorsQuery{}); !core.IsFailureCode(err, core.ErrResponse) {
			t.Fatal(body, err)
		}
	}
}
