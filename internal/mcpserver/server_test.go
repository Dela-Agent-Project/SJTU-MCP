package mcpserver

import (
	"net/http"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
)

func testClient(t *testing.T, svc *services.Client) *mcp.ClientSession {
	t.Helper()
	ctx := t.Context()
	st, ct := mcp.NewInMemoryTransports()
	srv := NewServer(svc, nil)
	serverSess, err := srv.Connect(ctx, st, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	t.Cleanup(func() { serverSess.Close() })

	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	clientSess, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { clientSess.Close() })
	return clientSess
}

type testTransport func(*http.Request) (*http.Response, error)

func (f testTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

type toolErrorCase struct {
	name string
	args map[string]any
	want string
}

// The real SDK validates each input before the service handles it.
func checkToolErrors(t *testing.T, cases []toolErrorCase) {
	t.Helper()
	ctx := t.Context()
	clientSess := testClient(t, services.NewClient(&core.Store{HomeDir: t.TempDir()}))
	for _, call := range cases {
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
