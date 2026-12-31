package mcpserver

import (
	"context"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
)

func TestMCPServerRegisters18ToolsAndEnforcesSignedOut(t *testing.T) {
	ctx := context.Background()
	store := &core.Store{HomeDir: t.TempDir()}
	svc := services.NewClient(store)

	st, ct := mcp.NewInMemoryTransports()
	srv := NewServer(svc)
	serverSess, err := srv.Connect(ctx, st, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	defer serverSess.Close()

	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	clientSess, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	defer clientSess.Close()

	listed, err := clientSess.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(listed.Tools) != 18 {
		t.Fatalf("expected 18 MCP tools, got %d", len(listed.Tools))
	}
	for _, tool := range listed.Tools {
		wantReadOnly := tool.Name != "download_sjtu_mail_attachment"
		if tool.Annotations == nil || tool.Annotations.ReadOnlyHint != wantReadOnly {
			t.Fatalf("tool %s readOnlyHint mismatch: %+v", tool.Name, tool.Annotations)
		}
		if tool.Annotations.DestructiveHint == nil || *tool.Annotations.DestructiveHint {
			t.Fatalf("tool %s destructiveHint should be false", tool.Name)
		}
	}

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

	// Protected tools fail cleanly with login instructions when signed out.
	for _, call := range []struct {
		name string
		args map[string]any
		want string
	}{
		{"get_sjtu_timetable", map[string]any{}, "login"},
		{"list_canvas_courses", map[string]any{}, "login canvas"},
		{"search_jcourse_courses", map[string]any{}, "login jcourse"},
		{"list_shuiyuan_categories", map[string]any{}, "login shuiyuan"},
		{"list_sjtu_mail_folders", map[string]any{}, "login mail"},
	} {
		res, err := clientSess.CallTool(ctx, &mcp.CallToolParams{Name: call.name, Arguments: call.args})
		if err != nil {
			t.Fatalf("%s transport error: %v", call.name, err)
		}
		if !res.IsError {
			t.Fatalf("%s should return IsError=true when signed out", call.name)
		}
		if tc, ok := res.Content[0].(*mcp.TextContent); !ok || !strings.Contains(tc.Text, call.want) {
			t.Fatalf("%s error text %q missing %q", call.name, tc.Text, call.want)
		}
	}
}
