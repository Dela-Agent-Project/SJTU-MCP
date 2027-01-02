package main

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

func buildTestBinary(t *testing.T) string {
	t.Helper()
	name := "sjtu-mcp"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	out := filepath.Join(t.TempDir(), name)
	args := []string{"build", "-o", out}
	if runtime.GOOS == "windows" {
		args = append(args, "-ldflags=-H=windowsgui")
	}
	cmd := exec.Command("go", append(args, ".")...)
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if combined, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build failed: %v\n%s", err, string(combined))
	}
	return out
}

// Use the checked-in contracts instead of the runtime catalog. Reclassifying
// an account tool as public must not change our expected result.
func expectedTools(t *testing.T) (all, public, selected, accounts map[string]bool) {
	t.Helper()
	all, public, selected, accounts = map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	files, err := filepath.Glob(filepath.Join("..", "..", "testdata", "tools", "*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("finding tool contracts: %v", err)
	}
	for _, file := range files {
		id := strings.TrimSuffix(filepath.Base(file), ".json")
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var service struct {
			Public bool `json:"public"`
			Tools  []struct {
				Name string `json:"name"`
			} `json:"tools"`
		}
		if err := json.Unmarshal(data, &service); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		// The independent JWB WebView has no credential-store status.
		if !service.Public && id != "jwb" {
			accounts[id] = true
		}
		for _, tool := range service.Tools {
			if tool.Name == "" || all[tool.Name] {
				t.Fatalf("%s: empty or duplicate tool %q", file, tool.Name)
			}
			all[tool.Name] = true
			if service.Public {
				public[tool.Name] = true
			}
			if id == "directory" || id == "jwc" {
				selected[tool.Name] = true
			}
		}
	}
	return
}

func TestBinaryCLIAndStdioMCP(t *testing.T) {
	built := buildTestBinary(t)
	bin := filepath.Join(filepath.Dir(built), "sjtu-mcp-v0.100.0 (1)"+filepath.Ext(built))
	if err := os.Rename(built, bin); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(t.TempDir(), "本地 安装")
	t.Setenv("SJTU_MCP_HOME", home)
	workingDir := t.TempDir()

	runCLI := func(args ...string) (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, bin, args...)
		cmd.Dir = workingDir
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	// 1. --version
	verOut, err := runCLI("--version")
	if err != nil || !strings.Contains(verOut, core.Version) {
		t.Fatalf("--version failed: err=%v out=%q", err, verOut)
	}

	// 2. --help
	helpOut, err := runCLI("--help")
	if err != nil || !strings.Contains(helpOut, "stdio MCP") || !strings.Contains(helpOut, "timetable") {
		t.Fatalf("--help failed: err=%v out=%q", err, helpOut)
	}

	// 3. search 作业 --json
	searchOut, err := runCLI("search", "作业", "--json")
	if err != nil {
		t.Fatalf("search failed: err=%v out=%q", err, searchOut)
	}
	var dirPayload struct {
		Services []struct {
			Name     string `json:"name"`
			URL      string `json:"url"`
			Category string `json:"category"`
		} `json:"services"`
	}
	if err := json.Unmarshal([]byte(searchOut), &dirPayload); err != nil || len(dirPayload.Services) != 1 || dirPayload.Services[0].Category != "课程与教务" {
		t.Fatalf("unexpected search JSON: err=%v out=%q", err, searchOut)
	}

	// 4. config --json
	cfgOut, err := runCLI("config", "--json")
	var config struct {
		Servers map[string]core.ServerSpec `json:"mcpServers"`
	}
	if err != nil || json.Unmarshal([]byte(cfgOut), &config) != nil {
		t.Fatalf("config --json failed: err=%v out=%q", err, cfgOut)
	}
	spec := config.Servers["sjtu"]
	installed := filepath.Join(home, "bin", filepath.Base(built))
	if spec.Command != installed || len(spec.Args) != 1 || spec.Args[0] != "mcp" {
		t.Fatalf("unexpected local MCP launch config: %+v", spec)
	}
	publicConfig, err := runCLI("config", "--services", "public")
	if err != nil || json.Unmarshal([]byte(publicConfig), &config) != nil {
		t.Fatalf("public config: %v %s", err, publicConfig)
	}
	public := config.Servers["sjtu"]
	if public.Command != installed || strings.Join(public.Args, " ") != "mcp --services public" {
		t.Fatalf("bad launch options %+v", public)
	}
	if out, err := runCLI("mcp", "--services", "public,secret-marker"); err == nil || !strings.Contains(out, "sjtu-mcp tools") || strings.Contains(out, "secret-marker") {
		t.Fatalf("invalid selection: %v %q", err, out)
	}
	// Simulate cleaning Downloads and opening a fresh terminal elsewhere.
	if err := os.Remove(bin); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Dir(installed)+string(os.PathListSeparator)+os.Getenv("PATH"))
	bin = "sjtu-mcp"
	if resolved, err := exec.LookPath(bin); err != nil || resolved != installed {
		t.Fatalf("expected installed command on PATH: %q, %v", resolved, err)
	}
	if output, err := runCLI("--version"); err != nil || strings.TrimSpace(output) != core.Version {
		t.Fatalf("installed CLI via PATH: %v, %q", err, output)
	}
	if again, err := runCLI("config", "--json"); err != nil || again != cfgOut {
		t.Fatalf("config changed after removing download: %v, %q", err, again)
	}

	// 5. status --json in isolated empty SJTU_MCP_HOME (never touches host keychain)
	statusOut, err := runCLI("status", "--json")
	if err != nil {
		t.Fatalf("status --json failed: err=%v out=%q", err, statusOut)
	}
	var statusPayload struct {
		State    string `json:"state"`
		Services []struct {
			ID    string `json:"id"`
			State string `json:"state"`
		} `json:"services"`
	}
	if err := json.Unmarshal([]byte(statusOut), &statusPayload); err != nil {
		t.Fatalf("invalid status JSON: %v\n%s", err, statusOut)
	}
	all, publicTools, selected, accounts := expectedTools(t)
	if statusPayload.State != "signed_out" || len(statusPayload.Services) != len(accounts) {
		t.Fatalf("unexpected status payload: %+v", statusPayload)
	}

	for _, svc := range statusPayload.Services {
		if !accounts[svc.ID] || svc.State != "signed_out" {
			t.Fatalf("unexpected account service %+v", svc)
		}
		delete(accounts, svc.ID)
	}

	// 6. Real OS-pipe stdio MCP test: both explicit `mcp` subcommand and zero-arg piped invocation.
	for _, tc := range []struct {
		name string
		args []string
		want map[string]bool
	}{
		{name: "explicit-mcp", args: spec.Args, want: all},
		{name: "no-arg-piped", args: nil, want: all},
		{name: "public-only", args: public.Args, want: publicTools},
		{name: "selected", args: []string{"mcp", "--services=directory,jwc"}, want: selected},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()

			agentHome := t.TempDir()
			cmd := exec.CommandContext(ctx, spec.Command, tc.args...)
			cmd.Dir = workingDir
			cmd.Env = append(os.Environ(), "SJTU_MCP_HOME="+agentHome)
			client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
			session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
			if err != nil {
				t.Fatalf("MCP connect failed: %v", err)
			}
			defer func() { _ = session.Close() }()

			got := map[string]bool{}
			for tool, err := range session.Tools(ctx, nil) {
				if err != nil {
					t.Fatalf("ListTools: %v", err)
				}
				if got[tool.Name] {
					t.Fatalf("duplicate registration: %s", tool.Name)
				}
				got[tool.Name] = true
			}
			if !maps.Equal(got, tc.want) {
				for name := range got {
					if !tc.want[name] {
						t.Errorf("unexpected tool %s", name)
					}
				}
				for name := range tc.want {
					if !got[name] {
						t.Errorf("missing tool %s", name)
					}
				}
				t.FailNow()
			}
			// Also try excluded tools directly by name, even if they are absent from tools/list.
			for name := range all {
				if tc.want[name] {
					continue
				}
				res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: map[string]any{}})
				if err == nil || !strings.Contains(err.Error(), "unknown tool") {
					t.Fatalf("%s should be unregistered: %v %+v", name, err, res)
				}
			}
			if _, err := os.Stat(filepath.Join(agentHome, "bin")); !os.IsNotExist(err) {
				t.Fatalf("MCP startup must not install: %v", err)
			}

			searchRes, err := session.CallTool(ctx, &mcp.CallToolParams{
				Name:      "search_sjtu_services",
				Arguments: map[string]any{"query": "作业"},
			})
			if err != nil || searchRes.IsError {
				t.Fatalf("search_sjtu_services failed: err=%v res=%+v", err, searchRes)
			}
			if tc.name == "public-only" || tc.name == "selected" {
				res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "get_sjtu_class_times", Arguments: map[string]any{}})
				if err != nil || res.IsError {
					t.Fatalf("selected class times: %v %+v", err, res)
				}
				return
			}

			ttRes, err := session.CallTool(ctx, &mcp.CallToolParams{
				Name:      "get_sjtu_timetable",
				Arguments: map[string]any{},
			})
			if err != nil || !ttRes.IsError {
				t.Fatalf("expected signed_out error for get_sjtu_timetable, err=%v res=%+v", err, ttRes)
			}
		})
	}
}
