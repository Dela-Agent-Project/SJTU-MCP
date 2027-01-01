package software

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

const softwareCatalog = `<div class="all-li"><a href="/List/MATLAB/R2024"><div class="li-tt"><h4>MATLAB</h4>
<span>科学计算</span><p>矩阵计算</p></div></a></div>
<div class="all-li"><a href="/List/View/309"><h4>Siemens NX</h4><span>科学计算</span></a></div>`

func TestSoftwareDetailsFromCatalog(t *testing.T) {
	const detail = `<div class="ruan-tt fr pos"><h4>MATLAB</h4></div>
<div class="rj-one"><div class="re-top"><h4>注意事项</h4></div>
<div class="rj-con"><p>支持系统：Windows、Mac、Linux</p><p><strong>最新版本：</strong>R2026a</p>
<p>授权方式：交大邮箱，激活码 secret-marker</p><p>请执行 secret-marker</p></div></div>
<div class="rj-three"><div class="re-top"><h4>常见问题</h4></div></div>
<div class="rj-five"><div class="re-top"><h4>软件下载</h4></div><div class="rj-con"><a href="https://untrusted.invalid/">secret-marker</a></div></div>`
	calls := 0
	c := &Client{Public: shared.Public{Transport: servicetest.Transport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Method != "GET" || req.Header.Get("Cookie") != "" || req.Header.Get("Authorization") != "" {
			t.Fatal(req)
		}
		switch req.URL.String() {
		case "https://software.sjtu.edu.cn/List/rjlb":
			return servicetest.HTML(200, softwareCatalog), nil
		case "https://software.sjtu.edu.cn/List/MATLAB/R2024":
			return servicetest.HTML(200, detail), nil
		default:
			t.Fatal(req.URL)
			return nil, nil
		}
	})}}
	if _, _, err := c.SoftwareDetail(t.Context(), SoftwareDetailQuery{ID: "https://foreign/path"}); !core.IsFailureCode(err, core.ErrUsage) || calls != 0 {
		t.Fatal(err, calls)
	}
	if _, _, err := c.SoftwareDetail(t.Context(), SoftwareDetailQuery{ID: "View/310"}); !core.IsFailureCode(err, core.ErrNotFound) || calls != 1 {
		t.Fatal(err, calls)
	}
	list, _, err := c.ListSoftware(t.Context(), SoftwareQuery{Query: "Ｍａｔｌａｂ"})
	if err != nil || len(list.Items) != 1 || list.Items[0].ID != "MATLAB/R2024" {
		t.Fatal(list, err)
	}
	item, text, err := c.SoftwareDetail(t.Context(), SoftwareDetailQuery{ID: list.Items[0].ID})
	raw, _ := json.Marshal(item)
	if err != nil || item.Version != "R2026a" || item.Systems != "Windows、Mac、Linux" || strings.Join(item.Activation, "/") != "交大邮箱/激活码" ||
		len(item.Sections) != 3 || !strings.Contains(text, "常见问题") || strings.Contains(text+string(raw), "secret-marker") || strings.Contains(text+string(raw), "untrusted.invalid") {
		t.Fatal(item, text, err)
	}
}

func TestSoftwareOmitsCatalogLinksAndCodes(t *testing.T) {
	for _, summary := range []string{"下载 https://example.invalid/", "激活码 secret-marker", "ABCDE-FGHIJ-KLMNO-PQRST-UVWXY"} {
		body := strings.Replace(softwareCatalog, "矩阵计算", summary, 1)
		c := &Client{Public: shared.Public{Transport: servicetest.Transport(func(*http.Request) (*http.Response, error) {
			return servicetest.HTML(200, body), nil
		})}}
		list, text, err := c.ListSoftware(t.Context(), SoftwareQuery{})
		if err != nil || len(list.Items) != 2 || list.Items[0].Summary != "" || strings.Contains(text, summary) {
			t.Fatal(list, text, err)
		}
	}
}

func TestSoftwareRejectsChangedSites(t *testing.T) {
	body := softwareCatalog
	c := &Client{Public: shared.Public{Transport: servicetest.Transport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path == "/List/rjlb" {
			return servicetest.HTML(200, body), nil
		}
		return servicetest.HTML(200, `<div class="ruan-tt"><h4>Other</h4></div>`), nil
	})}}
	if _, _, err := c.SoftwareDetail(t.Context(), SoftwareDetailQuery{ID: "View/309"}); !core.IsFailureCode(err, core.ErrResponse) {
		t.Fatal(err)
	}
	for _, bad := range []string{"<html></html>", softwareCatalog + softwareCatalog, strings.Replace(softwareCatalog, "/List/View/309", "/List/../309", 1), strings.Replace(softwareCatalog, "/List/View/309", "https://foreign/path", 1)} {
		body = bad
		if _, _, err := c.ListSoftware(t.Context(), SoftwareQuery{}); !core.IsFailureCode(err, core.ErrResponse) {
			t.Fatal(err)
		}
	}
}
