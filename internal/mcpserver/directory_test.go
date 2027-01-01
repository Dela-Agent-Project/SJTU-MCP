package mcpserver

import (
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
)

func TestDirectoryOffline(t *testing.T) {
	ctx := t.Context()
	clientSess := testClient(t, services.NewClient(&core.Store{HomeDir: t.TempDir()}))
	// Directory search works without login.
	dirRes, err := clientSess.CallTool(ctx, &mcp.CallToolParams{
		Name:      "search_sjtu_services",
		Arguments: map[string]any{"query": "邮箱"},
	})
	if err != nil || dirRes.IsError {
		t.Fatalf("search_sjtu_services failed: %+v err=%v", dirRes, err)
	}
	if tc, ok := dirRes.Content[0].(*mcp.TextContent); !ok || !strings.Contains(tc.Text, "mail.sjtu.edu.cn") {
		t.Fatalf("unexpected directory content: %+v", dirRes.Content)
	}
}
