package mcpserver

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
)

type serviceContract struct {
	Public bool           `json:"public"`
	Tools  []toolContract `json:"tools"`
}

type toolContract struct {
	Name        string   `json:"name"`
	Title       string   `json:"title"`
	Roles       []string `json:"roles,omitempty"`
	ReadOnly    bool     `json:"readOnly"`
	Destructive bool     `json:"destructive"`
	OpenWorld   bool     `json:"openWorld"`
	Description string   `json:"description"`
	Input       any      `json:"inputSchema"`
	Output      any      `json:"outputSchema,omitempty"`
}

var updateService = flag.String("update-service", "", "record the MCP contract for one service")

// Read the same tool schemas and descriptions a real MCP client receives. Compare
// to reviewed, per-service fixtures so changes to one service cannot silently
// redefine the expected permissions of others. To update one intentional change:
//
//	go test ./internal/mcpserver -run '^TestToolContracts$' -args -update-service=jcourse
func TestToolContracts(t *testing.T) {
	dir := filepath.Join("..", "..", "testdata", "tools")
	client := testClient(t, services.NewClient(&core.Store{HomeDir: t.TempDir()}))
	registered := make(map[string]*mcp.Tool)
	for tool, err := range client.Tools(t.Context(), nil) {
		if err != nil {
			t.Fatal(err)
		}
		if registered[tool.Name] != nil {
			t.Fatalf("duplicate MCP tool %q", tool.Name)
		}
		registered[tool.Name] = tool
	}
	public := append(services.PublicServices(), services.DirectoryService())
	all := append(public, services.AccountServices()...)
	seen := map[string]bool{}
	for i, s := range all {
		id := string(s.ID)
		if !filepath.IsLocal(id) || filepath.Base(id) != id || seen[id] || len(s.Tools) == 0 {
			t.Fatalf("invalid, duplicate or empty service %q", id)
		}
		seen[id] = true
		contract := serviceContract{Public: i < len(public)}
		for _, entry := range s.Tools {
			tool := registered[entry.Name]
			if tool == nil {
				t.Fatalf("%s: unknown or duplicate tool %q", id, entry.Name)
			}
			delete(registered, entry.Name)
			a := tool.Annotations
			if a == nil || a.DestructiveHint == nil || a.OpenWorldHint == nil || tool.InputSchema == nil || tool.Description == "" {
				t.Fatalf("missing schema, description or annotations for %s", entry.Name)
			}
			contract.Tools = append(contract.Tools, toolContract{
				Name: entry.Name, Title: tool.Title, Roles: entry.Roles, Description: tool.Description,
				ReadOnly: a.ReadOnlyHint, Destructive: *a.DestructiveHint, OpenWorld: *a.OpenWorldHint,
				Input: tool.InputSchema, Output: tool.OutputSchema,
			})
		}
		data, err := json.MarshalIndent(contract, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		data = append(data, '\n')
		path := filepath.Join(dir, id+".json")
		if *updateService == id {
			if err := os.WriteFile(path, data, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Error(err)
			continue
		}
		if !bytes.Equal(want, data) {
			line := 1
			for n := 0; n < min(len(want), len(data)) && want[n] == data[n]; n++ {
				if data[n] == '\n' {
					line++
				}
			}
			t.Errorf("%s:%d: MCP contract changed. Review the tool and, if intentional, record it with -update-service=%s", path, line, id)
		}
	}
	for name := range registered {
		t.Errorf("MCP tool missing from service catalog: %s", name)
	}
	if *updateService != "" && !seen[*updateService] {
		t.Errorf("unknown service %q", *updateService)
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range files {
		if !seen[strings.TrimSuffix(filepath.Base(path), ".json")] {
			t.Errorf("%s: service missing from catalog", path)
		}
	}
}
