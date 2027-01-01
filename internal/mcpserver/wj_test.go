package mcpserver

import (
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestWJPreviewOffline(t *testing.T) {
	client := testClient(t, services.NewClient(&core.Store{HomeDir: t.TempDir()}))
	resp, err := client.CallTool(t.Context(), &mcp.CallToolParams{Name: "preview_sjtu_questionnaire_draft", Arguments: map[string]any{
		"title": "活动报名", "questions": []any{map[string]any{"kind": "single", "title": "时段", "options": []string{"上午", "下午"}}, map[string]any{"kind": "text", "title": "上午场备注", "showIf": map[string]int{"question": 1, "option": 1}}},
	}})
	if err != nil || resp.IsError || !strings.Contains(resp.Content[0].(*mcp.TextContent).Text, "仅当第 1 题选中「上午」时显示") {
		t.Fatal(resp, err)
	}
}
