package mcpserver

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
)

func TestPublicNewsTool(t *testing.T) {
	client := testClient(t, &services.Client{HTTP: &http.Client{Transport: testTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != "https://news.sjtu.edu.cn/zhxw/index.html" {
			t.Errorf("unexpected URL: %s", req.URL)
		}
		body := `<a href="/zhxw/20261001/12.html"><p class="dot">新学期</p></a>`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}})
	res, err := client.CallTool(t.Context(), &mcp.CallToolParams{Name: "list_sjtu_news", Arguments: map[string]any{"query": "学期"}})
	if err != nil || res.IsError || res.StructuredContent == nil || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, "zhxw/20261001/12") {
		t.Fatalf("news: %+v err=%v", res, err)
	}
}
