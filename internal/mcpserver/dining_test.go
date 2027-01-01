package mcpserver

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
)

func TestPublicDiningComparison(t *testing.T) {
	client := testClient(t, &services.Client{HTTP: &http.Client{Transport: testTransport(func(req *http.Request) (*http.Response, error) {
		var body string
		switch req.URL.String() {
		case "https://campuslife.sjtu.edu.cn/api/jczs/main":
			body = `{"code":0,"data":[{"id":200,"name":"二餐","campus":"闵行","isOpen":1},{"id":700,"name":"七餐","campus":"闵行","isOpen":1}]}`
		case "https://campuslife.sjtu.edu.cn/api/jczs/sub?id=200", "https://campuslife.sjtu.edu.cn/api/jczs/sub?id=700":
			body = `{"code":0,"data":{"scheduleStatus":0,"subs":[{"name":"一楼","isOpen":1}]}}`
		default:
			t.Errorf("unexpected URL: %s", req.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}})
	res, err := client.CallTool(t.Context(), &mcp.CallToolParams{Name: "compare_sjtu_dining_indices", Arguments: map[string]any{"ids": []int{700, 200}}})
	if err != nil || res.IsError || res.StructuredContent == nil || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, "不足以比较") {
		t.Fatal(res, err)
	}
}

func TestDiningToolErrors(t *testing.T) {
	checkToolErrors(t, []toolErrorCase{
		{"search_sjtu_dining_guide", map[string]any{"campus": "校区"}, "参数无效"},
		{"compare_sjtu_dining_indices", map[string]any{"ids": []int{200, 200}}, "参数无效"},
	})
}
