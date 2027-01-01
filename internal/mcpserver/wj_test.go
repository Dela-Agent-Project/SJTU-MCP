package mcpserver

import (
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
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

func TestWJWriteArguments(t *testing.T) {
	checkToolErrors(t, []toolErrorCase{
		{"create_sjtu_questionnaire_draft", map[string]any{"title": "活动", "questions": []any{map[string]any{"kind": "text", "title": "备注"}}}, "login wj"},
		{"publish_sjtu_questionnaire", map[string]any{"id": 3}, "login wj"},
		{"publish_sjtu_questionnaire", map[string]any{"id": 3, "version": strings.Repeat("a", 64)}, "login wj"},
		{"publish_sjtu_questionnaire", map[string]any{"id": 3, "version": ""}, "版本编号"},
		{"publish_sjtu_questionnaire", map[string]any{"id": 3, "version": nil}, "version"},
		{"publish_sjtu_questionnaire", map[string]any{"id": 0}, "编号"},
		{"get_sjtu_questionnaire", map[string]any{"id": 0}, "参数无效"},
		{"get_sjtu_questionnaire_choice_stats", map[string]any{"id": 0}, "参数无效"},
		{"review_sjtu_questionnaire", map[string]any{"id": 3}, "login wj"},
		{"list_sjtu_questionnaires", map[string]any{"page": -1}, "参数无效"},
	})
}
