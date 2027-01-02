package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

func runTestCLI(t *testing.T, svc *services.Client, args ...string) (int, string, string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := Run(context.Background(), svc, args, &IO{
		Stdin:  strings.NewReader(""),
		Stdout: &out,
		Stderr: &errBuf,
		IsTTY:  func() bool { return false },
	})
	return code, out.String(), errBuf.String()
}

func TestJAccountLoginCLI(t *testing.T) {
	for _, tc := range []struct {
		args   []string
		target core.Service
		role   string
	}{
		{[]string{"login"}, core.ServiceTeaching, "student"},
		{[]string{"login", "teaching", "--role", "teacher"}, core.ServiceTeaching, "teacher"},
		{[]string{"login", "--role=student"}, core.ServiceTeaching, "student"},
		{[]string{"login", "--role=undergraduate"}, core.ServiceTeaching, "student"},
		{[]string{"login", "--role=graduate"}, core.ServiceTeaching, "graduate"},
		{[]string{"login", "activity"}, core.ServiceActivity, ""},
		{[]string{"login", "wj"}, core.ServiceWJ, ""},
		{[]string{"login", "share"}, core.ServiceShare, ""},
		{[]string{"login", "pan"}, core.ServicePan, ""},
	} {
		var stdout, stderr bytes.Buffer
		var called core.Service
		streams := &IO{
			Stdout: &stdout, Stderr: &stderr,
			IsTTY: func() bool { t.Fatal("jAccount must not prompt for a token"); return false },
			JAccountLogin: func(_ context.Context, _ *services.Client, target core.Service, role string, step func(string, bool)) error {
				called = target
				if role != tc.role {
					t.Fatalf("%v: login role=%q, want %q", tc.args, role, tc.role)
				}
				step("waiting", false)
				return nil
			},
		}
		c := services.NewClient(&core.Store{HomeDir: t.TempDir()})
		code := Run(t.Context(), c, append(tc.args, "--json"), streams)
		var res struct{ State, Service, Role string }
		if code != 0 || called != tc.target || stderr.Len() > 0 || json.Unmarshal(stdout.Bytes(), &res) != nil || res.State != "connected" {
			t.Fatalf("%v: code=%d service=%s out=%s err=%s", tc.args, code, called, &stdout, &stderr)
		}
		if res.Role != tc.role || tc.target != core.ServiceTeaching && res.Service != string(tc.target) {
			t.Fatalf("wrong role or service in login result: %v", res)
		}
		called = ""
		stdout.Reset()
		if code := Run(t.Context(), c, append(tc.args, "--help"), streams); code != 0 || called != "" || !strings.Contains(stdout.String(), "jAccount") {
			t.Fatalf("help should explain login without opening a window: %v", tc.args)
		}
	}
}

func TestInvalidTeachingLoginRole(t *testing.T) {
	svc := services.NewClient(&core.Store{HomeDir: t.TempDir()})
	for _, args := range [][]string{
		{"login", "--role=guest"},
		{"login", "--role="},
		{"login", "canvas", "--role=teacher"},
		{"login", "activity", "--role=student"},
		{"login", "wj", "--role=teacher"},
		{"login", "share", "--role=teacher"},
		{"login", "pan", "--role=teacher"},
		{"login", "canvas", "--role=graduate"},
		{"login", "--role=teacher", "--role=student"},
	} {
		var out bytes.Buffer
		code := Run(t.Context(), svc, append(args, "--json"), &IO{
			Stdout: &out,
			JAccountLogin: func(context.Context, *services.Client, core.Service, string, func(string, bool)) error {
				t.Fatalf("opened login for %v", args)
				return nil
			},
		})
		if code == 0 || !strings.Contains(out.String(), "usage") {
			t.Errorf("%v: code=%d output=%q", args, code, &out)
		}
	}
}

func TestCLISearchHelpVersionConfigAndStatus(t *testing.T) {
	store := &core.Store{HomeDir: t.TempDir()}
	svc := services.NewClient(store)

	if code, out, _ := runTestCLI(t, svc, "timetable", "--periods"); code != 0 || !strings.Contains(out, "18:00–20:20") {
		t.Fatalf("class times: code=%d out=%q", code, out)
	}

	code, out, _ := runTestCLI(t, svc, "search", "Ｃａｎｖａｓ", "作业")
	if code != 0 || strings.TrimSpace(out) != "Canvas 在线教学平台  https://oc.sjtu.edu.cn/" {
		t.Fatalf("search: code=%d out=%q", code, out)
	}
	code, out, _ = runTestCLI(t, svc, "--version")
	if code != 0 || strings.TrimSpace(out) != core.Version {
		t.Fatalf("version: code=%d out=%q", code, out)
	}
	code, out, _ = runTestCLI(t, svc, "config", "--json")
	if code != 0 {
		t.Fatalf("config failed: %d %s", code, out)
	}
	var cfg map[string]any
	if err := json.Unmarshal([]byte(out), &cfg); err != nil {
		t.Fatalf("invalid config json: %v", err)
	}
	sjtu := cfg["mcpServers"].(map[string]any)["sjtu"].(map[string]any)
	if args, ok := sjtu["args"].([]any); !ok || len(args) != 1 || args[0] != "mcp" {
		t.Fatalf("unexpected mcp args: %+v", sjtu)
	}

	code, out, _ = runTestCLI(t, svc, "status", "--json")
	if code != 0 {
		t.Fatalf("signed-out status should exit 0, got %d", code)
	}
	var st map[string]any
	_ = json.Unmarshal([]byte(out), &st)
	if st["state"] != "signed_out" {
		t.Fatalf("expected signed_out, got %+v", st)
	}
}

func TestAccountHelpHasNoSideEffects(t *testing.T) {
	for _, args := range [][]string{
		{"logout", "--help"},
		{"logout", "shuiyuan", "-h", "--json"},
		{"logout", "shuiyuan", "--revoke", "--help"},
		{"status", "-h"},
		{"status", "--help", "shuiyuan", "--json"},
		{"doctor", "--help"},
		{"doctor", "-h", "--json"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			store := &core.Store{HomeDir: t.TempDir(), Keyring: servicetest.NewKeyring()}
			svc := services.NewClient(store)
			svc.HTTP.Transport = servicetest.Transport(func(r *http.Request) (*http.Response, error) {
				t.Errorf("help requested %s %s", r.Method, r.URL.Path)
				return servicetest.JSON(http.StatusOK, `{"success":true}`), nil
			})
			cred := core.ShuiyuanCredential{Key: "test-key", ClientID: "test-client"}
			if args[0] != "doctor" {
				if err := store.SaveShuiyuan(t.Context(), cred); err != nil {
					t.Fatal(err)
				}
			}
			code, out, stderr := runTestCLI(t, svc, args...)
			if args[0] == "doctor" {
				if entries, err := os.ReadDir(store.HomeDir); err != nil || len(entries) != 0 {
					t.Errorf("doctor help touched data directory: %v, %v", entries, err)
				}
			} else {
				got, err := core.WithCredential(t.Context(), store, core.ServiceShuiyuan, core.ValidateShuiyuan,
					func(c core.ShuiyuanCredential, _ string) (core.ShuiyuanCredential, error) { return c, nil })
				if err != nil || got != cred {
					t.Errorf("help changed stored credential: %v", err)
				}
			}
			if slices.Contains(args, "--json") {
				var response struct{ Help string }
				if err := json.Unmarshal([]byte(out), &response); err != nil {
					t.Fatal(err)
				}
				out = response.Help
			}
			if code != 0 || stderr != "" || strings.TrimSpace(out) != HelpText() {
				t.Errorf("expected help, got exit %d stdout=%q stderr=%q", code, out, stderr)
			}
		})
	}
}

func TestCLIRejectsInvalidFlagsWithoutLeakingSecrets(t *testing.T) {
	checkInvalidFlags(t, [][]string{
		{"tools", "--services", ""},
		{"tools", "--services", "public,"},
		{"tools", "--services", "public,secret-marker"},
		{"tools", "--services", "teaching,teaching"},
		{"tools", "--services", "dining", "--services", "mail"},
		{"tools", "--local"},
		{"tools", "--query", " "},
		{"config", "--services", "secret-marker"},
		{"config", "--services="},
		{"config", "--query", "secret-marker"},
		{"unsupported"},
		{"login", "secret-marker"},
		{"login", "--password", "secret-marker"},
		{"login", "--stdin"},
		{"logout", "canvas", "--revoke"},
		{"logout", "canvas", "--revoke", "--help"},
		{"logout", "--revoke", "-h"},
		{"logout", "--help", "secret-marker"},
		{"logout", "mail", "canvas", "--help"},
		{"status", "secret-marker", "-h"},
		{"status", "--revoke", "--help"},
		{"doctor", "canvas", "--help"},
		{"doctor", "--help", "-h"},
	})
}

func checkInvalidFlags(t *testing.T, badCases [][]string) {
	t.Helper()
	svc := services.NewClient(&core.Store{HomeDir: t.TempDir(), Keyring: servicetest.NewKeyring()})
	for _, args := range badCases {
		code, out, errOut := runTestCLI(t, svc, append(args, "--json")...)
		if code != 1 {
			t.Fatalf("%v: expected exit 1, got %d", args, code)
		}
		if strings.Contains(out+errOut, "secret-marker") {
			t.Fatalf("%v: leaked secret marker", args)
		}
		var env struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(out), &env); err != nil || env.Error.Code != "usage" {
			t.Fatalf("%v: expected usage error JSON, got %q", args, out)
		}
	}
}

func TestServiceCommandDispatch(t *testing.T) {
	svc := services.NewClient(&core.Store{HomeDir: t.TempDir()})
	seen := map[string]bool{}
	for _, cmd := range serviceCommands {
		if seen[cmd.name] || cmd.summary == "" || cmd.help == "" || cmd.run == nil {
			t.Fatalf("duplicate or incomplete service command %q", cmd.name)
		}
		seen[cmd.name] = true
		for _, args := range [][]string{{cmd.name}, {cmd.name, "--help"}, {cmd.name, "-h"}} {
			if code, out, stderr := runTestCLI(t, svc, args...); code != 0 || out != cmd.help+"\n" || stderr != "" {
				t.Fatalf("help for %v: %d %q %q", args, code, out, stderr)
			}
		}
		code, out, stderr := runTestCLI(t, svc, cmd.name, "--help", "--json")
		var response struct{ Help string }
		if code != 0 || stderr != "" || json.Unmarshal([]byte(out), &response) != nil || response.Help != cmd.help {
			t.Fatalf("JSON help for %s: %d %q %q", cmd.name, code, out, stderr)
		}
		checkInvalidFlags(t, [][]string{{cmd.name, "unknown-secret-marker"}})
	}
	catalog, err := services.SelectServices(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, service := range catalog {
		switch service.ID {
		case "notices", "logistics", "directory", core.ServiceTeaching:
			// These use news subcommands, search, timetable and exams.
		default:
			if !seen[string(service.ID)] {
				t.Errorf("missing service command for %q", service.ID)
			}
		}
	}
}

func readmeCategories(doc []byte) map[string]map[string]string {
	sections := map[string]map[string]string{}
	var section map[string]string
	for line := range strings.Lines(string(doc)) {
		if strings.HasPrefix(line, "#") {
			title := strings.TrimSpace(strings.TrimLeft(line, "#"))
			if sections[title] == nil {
				sections[title] = map[string]string{}
			}
			section = sections[title]
			continue
		}
		if section != nil {
			for i, code := range strings.Split(line, "`") {
				if i%2 == 1 {
					section[code] = line
				}
			}
		}
	}
	return sections
}

// The desktop, CLI and MCP share a catalog. Keep the copyable service ids
// and tool names in the same categories in docs/capabilities.md.
func TestReadmeMatchesToolCategories(t *testing.T) {
	doc, err := os.ReadFile("../../docs/capabilities.md")
	if err != nil {
		t.Fatal(err)
	}
	sections := readmeCategories(doc)
	catalog, err := services.SelectServices(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, service := range catalog {
		entries := sections[service.Group]
		// New tools may be documented in their service's own README.
		path := filepath.Join("..", "services", string(service.ID), "README.md")
		local, err := os.ReadFile(path)
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		details := readmeCategories(local)[service.Group]
		if entries[string(service.ID)] == "" {
			t.Errorf("docs/capabilities.md %q missing service id %q", service.Group, service.ID)
		}
		for _, tool := range service.Tools {
			row := entries[tool.Name]
			if row == "" {
				row = details[tool.Name]
			}
			if row == "" {
				t.Errorf("docs/capabilities.md %q missing %s tool %q", service.Group, service.ID, tool.Name)
			} else if strings.HasPrefix(strings.TrimSpace(row), "|") && !strings.Contains(row, "`"+string(service.ID)+"`") {
				t.Errorf("docs/capabilities.md row for %s must list service %q", tool.Name, service.ID)
			}
		}
	}
}

func TestToolCatalogAndSelection(t *testing.T) {
	svc := services.NewClient(&core.Store{HomeDir: t.TempDir()})
	svc.Store.UpdateBlocked = true
	if code, out, _ := runTestCLI(t, svc, "config", "--services", "public", "--json"); code == 0 || strings.Contains(out, "mcpServers") || !strings.Contains(out, "旧版") {
		t.Fatalf("stale install: %d %s", code, out)
	}
	if code, out, _ := runTestCLI(t, svc, "config"); code != 0 || !strings.Contains(out, "mcpServers") {
		t.Fatalf("unscoped fallback changed: %d %s", code, out)
	}
	svc.Store.UpdateBlocked = false
	code, raw, errText := runTestCLI(t, svc, "tools", "--json")
	var list struct {
		Total    int                  `json:"total"`
		Services []shared.ServiceMeta `json:"services"`
	}
	if code != 0 || errText != "" || json.Unmarshal([]byte(raw), &list) != nil || len(list.Services) == 0 {
		t.Fatalf("catalog: %d %s", code, errText)
	}
	public, err := MCPToolNames([]string{"--services", "public"})
	if err != nil || !public["search_sjtu_services"] {
		t.Fatal(public, err)
	}
	plus, err := MCPToolNames([]string{"--services=public, canvas"})
	if err != nil || !plus["list_canvas_assignment_grades"] || plus["read_sjtu_mail"] {
		t.Fatal(plus, err)
	}
	total := 0
	seen := map[core.Service]bool{}
	for _, s := range list.Services {
		_, stored := core.ParseService(string(s.ID))
		login := stored || s.ID == "jwb"
		names, err := MCPToolNames([]string{"--services", string(s.ID)})
		if err != nil || len(names) == 0 || len(names) != len(s.Tools) || s.Group == "" || seen[s.ID] || login != (s.Group == "账号服务") {
			t.Fatalf("invalid service %s %v", s.ID, err)
		}
		seen[s.ID] = true
		for _, tool := range s.Tools {
			if !names[tool.Name] || public[tool.Name] == login || plus[tool.Name] != (!login || s.ID == core.ServiceCanvas) {
				t.Fatalf("unexpected selection %s: %s", s.ID, tool.Name)
			}
			total++
		}
	}
	if total != list.Total {
		t.Fatalf("expected %d tools, found %d", list.Total, total)
	}
	if names, err := MCPToolNames(nil); names != nil || err != nil {
		t.Fatalf("default: %v %v", names, err)
	}
	for _, args := range [][]string{{"--services="}, {"--services", " "}, {"--services", "public,,mail"}, {"--services", "public,unknown"}, {"--services", "jwc", "mail"}, {"--services", "jwc", "--services", "mail"}, {"--query", "teaching"}, {"--json"}, {"--services"}} {
		if names, err := MCPToolNames(args); names != nil || !core.IsFailureCode(err, core.ErrUsage) {
			t.Fatalf("%v accepted: %v %v", args, names, err)
		}
	}
	if code, text, _ := runTestCLI(t, svc, "tools", "--services", "jwc,library", "--query", "时间"); code != 0 || !strings.Contains(text, "get_sjtu_class_times") || strings.Contains(text, "get_sjtu_timetable") {
		t.Fatalf("search: %d %s", code, text)
	}
	for query, want := range map[string]string{
		"ＣＡＮＶＡＳ　截止": "list_canvas_deadlines", "日历  课表": "export_sjtu_timetable_calendar",
		"校园网址": "search_sjtu_services", "ddl": "list_canvas_deadlines",
		"巴士 时刻表": "get_sjtu_bus_timetable", "校车 徐汇": "get_sjtu_commute_timetable",
		"空教室": "list_sjtu_study_rooms", "校园卡": "list_sjtu_it_guides",
		"研究生课表": "get_sjtu_timetable", "研究生 考试": "exam_schedule", "教学信息服务网 教师 开课": "offerings",
		"生存手册": "search_sjtu_student_guides", "校园网 VPN": "list_sjtu_it_guides",
	} {
		if code, text, _ := runTestCLI(t, svc, "tools", "--query", query); code != 0 || !strings.Contains(text, want) || strings.Contains(text, "list_canvas_files") {
			t.Fatalf("tool search %q: %d %s", query, code, text)
		}
	}
	if code, text, _ := runTestCLI(t, svc, "tools", "--services", "public", "--query", "Canvas 截止", "--json"); code != 0 || !strings.Contains(text, `"total":0`) {
		t.Fatalf("account tool in public search: %d %s", code, text)
	}
	if code, text, _ := runTestCLI(t, svc, "tools", "--services", "directory", "--query", "ＣＡＮＶＡＳ", "--json"); code != 0 || !strings.Contains(text, `"services":[]`) || !strings.Contains(text, `"total":0`) {
		t.Fatalf("empty: %d %s", code, text)
	}
}
