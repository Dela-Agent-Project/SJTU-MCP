package mcpserver

import (
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
)

func TestJWCOffline(t *testing.T) {
	ctx := t.Context()
	clientSess := testClient(t, services.NewClient(&core.Store{HomeDir: t.TempDir()}))
	periods, err := clientSess.CallTool(ctx, &mcp.CallToolParams{Name: "get_sjtu_class_times", Arguments: map[string]any{}})
	if err != nil || periods.IsError || !strings.Contains(periods.Content[0].(*mcp.TextContent).Text, "18:00–20:20") {
		t.Fatalf("class times: %+v %v", periods, err)
	}

	calendar, err := clientSess.CallTool(ctx, &mcp.CallToolParams{Name: "get_sjtu_academic_calendar", Arguments: map[string]any{"year": "2026-2027"}})
	if err != nil || calendar.IsError || !strings.Contains(calendar.Content[0].(*mcp.TextContent).Text, "第 12 周周一") {
		t.Fatalf("academic calendar: %+v %v", calendar, err)
	}
	week, err := clientSess.CallTool(ctx, &mcp.CallToolParams{Name: "get_sjtu_teaching_week", Arguments: map[string]any{"date": "2026-09-20"}})
	if err != nil || week.IsError || !strings.Contains(week.Content[0].(*mcp.TextContent).Text, "第 3 周周五") {
		t.Fatalf("teaching week: %+v %v", week, err)
	}
}

func TestJWCToolErrors(t *testing.T) {
	checkToolErrors(t, []toolErrorCase{
		{"get_sjtu_teaching_week", map[string]any{"date": "2027-09-06"}, "内置校历覆盖"},
		{"get_sjtu_academic_calendar", map[string]any{"year": "2027-2028"}, "内置校历仅含"},
	})
}
