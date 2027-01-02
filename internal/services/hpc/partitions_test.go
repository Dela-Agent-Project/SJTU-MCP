package hpc

import (
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

func TestHPCPartitions(t *testing.T) {
	body := `<h2>甲平台<a href="#">¶</a></h2>
    <table><tr><th>队列</th><th>架构</th><th>参数</th><th>节点数量</th></tr>
    <tr><td>debug/cpu</td><td>x86</td><td><p>CPU: 2 x 32 cores</p><p>Mem: 512GB</p></td><td>12</td></tr></table>
    <h2>乙平台</h2><table><tr><th>队列</th><th>参数</th><th>节点数量</th></tr>
    <tr><td>gpu</td><td>GPU: A100</td><td>8(4卡/节点)</td></tr></table>`
	c := &Client{Public: shared.Public{Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.URL.String() != computeSystems || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Fatal(r.URL)
		}
		return servicetest.HTML(200, body), nil
	})}}
	out, text, err := c.ListHPCPartitions(t.Context(), HPCPartitionsQuery{})
	if err != nil || len(out.Items) != 2 || out.Items[0].Queue != "debug/cpu" || out.Items[0].Architecture != "x86" || out.Items[1].Architecture != "" || out.Items[1].Nodes != "8(4卡/节点)" || !strings.Contains(text, "Mem: 512GB") {
		t.Fatal(out, text, err)
	}
	out, _, err = c.ListHPCPartitions(t.Context(), HPCPartitionsQuery{Query: "乙 ａ１００"})
	if err != nil || len(out.Items) != 1 || out.Items[0].Platform != "乙平台" {
		t.Fatal(out, err)
	}
	out, _, err = c.ListHPCPartitions(t.Context(), HPCPartitionsQuery{Query: "乙 x86"})
	if err != nil || len(out.Items) != 0 {
		t.Fatal(out, err)
	}
	for _, bad := range []string{strings.Replace(body, "节点数量", "空闲节点", 1), strings.Replace(body, "<td>x86</td>", "", 1), "<h1>登录</h1>"} {
		body = bad
		if _, _, err := c.ListHPCPartitions(t.Context(), HPCPartitionsQuery{}); !core.IsFailureCode(err, core.ErrResponse) {
			t.Fatal(err)
		}
	}
}
