package main

import (
	"context"
	"encoding/json"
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
	cmd := exec.Command("go", "build", "-o", out, ".")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if combined, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build failed: %v\n%s", err, string(combined))
	}
	return out
}

func TestBinaryCLIAndStdioMCP(t *testing.T) {
	bin := buildTestBinary(t)
	home := t.TempDir()
	env := append(os.Environ(), "SJTU_MCP_HOME="+home)

	runCLI := func(args ...string) (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, bin, args...)
		cmd.Env = env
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
			Name string `json:"name"`
			URL  string `json:"url"`
		} `json:"services"`
	}
	if err := json.Unmarshal([]byte(searchOut), &dirPayload); err != nil || len(dirPayload.Services) == 0 {
		t.Fatalf("unexpected search JSON: err=%v out=%q", err, searchOut)
	}

	// 4. config --json
	cfgOut, err := runCLI("config", "--json")
	if err != nil || !strings.Contains(cfgOut, `"mcp"`) {
		t.Fatalf("config --json failed: err=%v out=%q", err, cfgOut)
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
	if statusPayload.State != "signed_out" || len(statusPayload.Services) != 5 {
		t.Fatalf("unexpected status payload: %+v", statusPayload)
	}

	// 6. Real OS-pipe stdio MCP test: both explicit `mcp` subcommand and zero-arg piped invocation.
	for _, tc := range []struct {
		name string
		args []string
	}{
		{name: "explicit-mcp", args: []string{"mcp"}},
		{name: "no-arg-piped", args: nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()

			cmd := exec.CommandContext(ctx, bin, tc.args...)
			cmd.Env = env
			client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
			session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
			if err != nil {
				t.Fatalf("MCP connect failed: %v", err)
			}
			defer func() { _ = session.Close() }()

			tools, err := session.ListTools(ctx, nil)
			if err != nil {
				t.Fatalf("ListTools failed: %v", err)
			}
			if len(tools.Tools) != 31 {
				t.Fatalf("expected 31 MCP tools, got %d", len(tools.Tools))
			}

			searchRes, err := session.CallTool(ctx, &mcp.CallToolParams{
				Name:      "search_sjtu_services",
				Arguments: map[string]any{"query": "作业"},
			})
			if err != nil || searchRes.IsError {
				t.Fatalf("search_sjtu_services failed: err=%v res=%+v", err, searchRes)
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
