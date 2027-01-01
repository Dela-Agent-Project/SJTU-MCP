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
	if statusPayload.State != "signed_out" || len(statusPayload.Services) != 7 {
		t.Fatalf("unexpected status payload: %+v", statusPayload)
	}

	// 6. Real OS-pipe stdio MCP test: both explicit `mcp` subcommand and zero-arg piped invocation.
	for _, tc := range []struct {
		name string
		args []string
	}{
		{name: "explicit-mcp", args: spec.Args},
		{name: "no-arg-piped", args: nil},
		{name: "public-only", args: public.Args},
		{name: "selected", args: []string{"mcp", "--services=directory,jwc"}},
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

			tools, err := session.ListTools(ctx, nil)
			if err != nil {
				t.Fatalf("ListTools failed: %v", err)
			}
			if tc.name == "public-only" || tc.name == "selected" {
				want := 6
				if tc.name == "public-only" {
					want = 52
				}
				if len(tools.Tools) != want {
					t.Fatalf("expected %d selected tools, got %d", want, len(tools.Tools))
				}
				// Keep this expectation independent of the service catalog. Moving
				// an account tool into a public group must break the test.
				hidden := strings.Fields(`
					get_sjtu_timetable list_sjtu_free_periods export_sjtu_timetable_calendar
					exam_schedule export_sjtu_exam_calendar grades grade_details gpa study_progress
					training_plan program_plans download_plan course_equivalences offerings syllabi syllabus teaching_progress
					list_canvas_events list_canvas_courses get_canvas_syllabus list_canvas_assignment_groups list_canvas_deadlines get_canvas_assignment_summary
					export_canvas_deadline_calendar list_canvas_missing_assignments list_canvas_assignments get_canvas_assignment_requirements
					list_canvas_assignment_grades list_canvas_quizzes list_canvas_announcements
					list_canvas_recent_announcements list_canvas_discussions list_canvas_folders list_canvas_files
					list_canvas_modules list_canvas_module_items list_canvas_pages read_canvas_page download_canvas_file
					list_canvas_videos get_canvas_video_subtitles get_canvas_video_summary
					list_my_jcourse_courses list_jcourse_filters search_jcourse_courses get_jcourse_course
					list_jcourse_hot_courses get_jcourse_review_trend list_jcourse_reviews search_jcourse_reviews
					get_jcourse_review search_jcourse_teachers list_shuiyuan_categories list_shuiyuan_topics
					search_shuiyuan_topics read_shuiyuan_topic list_sjtu_mail_folders count_sjtu_mail
					search_sjtu_mail read_sjtu_mail download_sjtu_mail_attachment
					search_sjtu_share_courses list_sjtu_share_materials get_sjtu_share_material_feedback purchase_sjtu_share_material download_sjtu_share_material
					list_sjtu_activity_types list_sjtu_activities get_sjtu_activity
				`)
				if tc.name == "selected" {
					hidden = append(hidden, "list_sjtu_news", "list_sjtu_recent_notices")
				}
				for _, name := range hidden {
					res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: map[string]any{}})
					if err == nil || !strings.Contains(err.Error(), "unknown tool") {
						t.Fatalf("%s should be unregistered: %v %+v", name, err, res)
					}
				}
			} else if len(tools.Tools) != 121 {
				t.Fatalf("expected 121 MCP tools, got %d", len(tools.Tools))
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
