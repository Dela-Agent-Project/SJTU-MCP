package mcpserver

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
)

func TestStudyRoomsTool(t *testing.T) {
	client := testClient(t, &services.Client{HTTP: &http.Client{Transport: testTransport(func(req *http.Request) (*http.Response, error) {
		body := `{"code":200,"data":{"freeClassRoomList":"[{\"name\":\"上院201\",\"buildName\":\"上院\",\"classRoomType\":\"自修教室\",\"seatNum\":\"62\",\"realTimeNum\":0}]"}}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}})
	res, err := client.CallTool(t.Context(), &mcp.CallToolParams{Name: "list_sjtu_study_rooms", Arguments: map[string]any{"building": "上院"}})
	if err != nil || res.IsError || res.StructuredContent == nil || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, "上院201") {
		t.Fatalf("study rooms: %+v err=%v", res, err)
	}
}
