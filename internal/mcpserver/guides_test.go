package mcpserver

import (
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
)

func TestGuidesOffline(t *testing.T) {
	ctx := t.Context()
	clientSess := testClient(t, services.NewClient(&core.Store{HomeDir: t.TempDir()}))
	notes, err := clientSess.CallTool(ctx, &mcp.CallToolParams{Name: "search_sjtu_course_notes", Arguments: map[string]any{"query": "高数", "category": "math"}})
	if err != nil || notes.IsError || !strings.Contains(notes.Content[0].(*mcp.TextContent).Text, "MATH1201") {
		t.Fatalf("course notes: %+v %v", notes, err)
	}
}

func TestGuidesToolErrors(t *testing.T) {
	checkToolErrors(t, []toolErrorCase{
		{"search_sjtu_course_notes", map[string]any{"page": 0}, "参数无效"},
		{"search_sjtu_course_notes", map[string]any{"category": "wrong"}, "参数无效"},
	})
}
