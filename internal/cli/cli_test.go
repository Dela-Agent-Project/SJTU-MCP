package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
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
		{[]string{"login", "wj"}, core.ServiceWJ, ""},
		{[]string{"login", "activity"}, core.ServiceActivity, ""},
		{[]string{"login", "share"}, core.ServiceShare, ""},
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
		{"login", "share", "--role=teacher"},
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

func TestAcademicCalendarCLI(t *testing.T) {
	svc := services.NewClient(&core.Store{HomeDir: t.TempDir()})
	for _, year := range []string{"2025-2026", "2026-2027"} {
		code, out, stderr := runTestCLI(t, svc, "jwc", "calendar", "--year", year, "--json")
		var calendar services.AcademicCalendar
		if code != 0 || stderr != "" || json.Unmarshal([]byte(out), &calendar) != nil || calendar.AcademicYear != year || len(calendar.Items) == 0 {
			t.Fatal(year, code, out, stderr)
		}
	}
}

func TestExamsCLIRequiresLogin(t *testing.T) {
	svc := services.NewClient(&core.Store{HomeDir: t.TempDir()})
	for _, args := range [][]string{{"exams", "--page", "2"}, {"exams", "--graduate", "--page", "2"}, {"exams", "--semester", "2026-2027-1", "--export-ics"}} {
		if code, out, stderr := runTestCLI(t, svc, args...); code != 1 || !strings.Contains(out+stderr, "login") {
			t.Fatal(code, out, stderr)
		}
	}
}

func TestGraduateExamCalendarMustNotUseUndergraduateRecords(t *testing.T) {
	svc := services.NewClient(&core.Store{HomeDir: t.TempDir()})
	code, out, stderr := runTestCLI(t, svc, "exams", "--graduate", "--export-ics")
	if code == 0 || !strings.Contains(out+stderr, "暂不支持") {
		t.Fatal(code, out, stderr)
	}
}

func TestGraduateTimetableCLIRequiresLogin(t *testing.T) {
	svc := services.NewClient(&core.Store{HomeDir: t.TempDir()})
	for _, args := range [][]string{{"timetable", "--graduate", "--week", "2"}, {"timetable", "--graduate", "--tomorrow", "--free"}, {"timetable", "--graduate", "--week", "all", "--export-ics"}} {
		if code, out, stderr := runTestCLI(t, svc, args...); code != 1 || !strings.Contains(out+stderr, "login") {
			t.Fatal(args, code, out, stderr)
		}
	}
}

func TestJCourseCombinedFiltersReachLogin(t *testing.T) {
	svc := services.NewClient(&core.Store{HomeDir: t.TempDir()})
	code, out, errOut := runTestCLI(t, svc, "jcourse", "courses", "--query", "abc", "--teacher", "23", "--credit", "2.5", "--categories", "CORE,ELECTIVE", "--years", "2025,2026", "--has-review", "false", "--ascend")
	if code != 1 || !strings.Contains(out+errOut, "login jcourse") {
		t.Fatal(code, out, errOut)
	}
}

func TestCanvasDownloadCLIRequiresLogin(t *testing.T) {
	svc := services.NewClient(&core.Store{HomeDir: t.TempDir()})
	for _, extra := range [][]string{nil, {"--assignment", "6"}} {
		args := append([]string{"canvas", "download", "--course", "8", "--file", "43", "--confirm-save"}, extra...)
		if code, out, stderr := runTestCLI(t, svc, args...); code != 1 || !strings.Contains(out+stderr, "login canvas") {
			t.Fatal(code, out, stderr)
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

func TestCLIRejectsInvalidFlagsWithoutLeakingSecrets(t *testing.T) {
	store := &core.Store{HomeDir: t.TempDir()}
	svc := services.NewClient(store)

	badCases := [][]string{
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
		{"software", "list", "--query", "--json"},
		{"software", "list", "--id", "secret-marker"},
		{"software", "detail"},
		{"software", "detail", "--id", "https://secret-marker"},
		{"mirrors", "list", "--page", "0"},
		{"mirrors", "list", "--server", "secret-marker"},
		{"mirrors", "list", "--query", "--page", "2"},
		{"it", "list", "--service", "secret-marker"},
		{"it", "read", "--id", "https://secret-marker"},
		{"it", "read", "--query", "secret-marker"},
		{"it", "list", "--id", "secret-marker"},
		{"hpc", "search", "--topic", "secret-marker"},
		{"hpc", "search", "--source", "wiki"},
		{"hpc", "search", "--page", "0"},
		{"guides", "search", "--topic", "app"},
		{"guides", "search", "--source", "secret-marker"},
		{"guides", "search", "--page", "0"},
		{"guides", "search", "--query", "--json"},
		{"canvas", "deadlines", "--export-ics", "--page", "1"},
		{"canvas", "deadlines", "--export-ics", "--days", "91"},
		{"canvas", "deadlines", "--export-ics", "--limit", "1"},
		{"canvas", "deadlines", "--export-ics", "--query="},
		{"canvas", "deadlines", "--export-ics", "--path", "secret-marker"},
		{"canvas", "missing", "--export-ics"},
		{"timetable", "--week", "all"},
		{"timetable", "--export-ics"},
		{"exams", "--export-ics", "--page", "1"},
		{"exams", "--export-ics", "--semester="},
		{"exams", "--export-ics", "--semester", "secret-marker"},
		{"exams", "--export-ics", "--path", "secret-marker"},
		{"exams", "--page", "0"},
		{"exams", "--page", "10001"},
		{"timetable", "--export-ics", "--week", "31"},
		{"timetable", "--export-ics", "--week", "current", "--free"},
		{"timetable", "--export-ics", "--week", "all", "--today"},
		{"timetable", "--export-ics", "--week", "all", "--date="},
		{"timetable", "--export-ics", "--week", "all", "--semester="},
		{"timetable", "--export-ics", "--week", "all", "--path", "secret-marker"},
		{"timetable", "--periods", "--today"},
		{"timetable", "--periods", "--free"},
		{"timetable", "--free", "--week", "next"},
		{"timetable", "--free", "--weekday", "0"},
		{"timetable", "--free", "--date", "secret-marker"},
		{"library", "databases", "--id", "secret-marker"},
		{"library", "databases", "--page", "0"},
		{"bus", "commute"},
		{"bus", "commute", "--from", "secret-marker"},
		{"bus", "commute", "--from", "闵行", "--id", "1"},
		{"gates", "list", "--id", "secret-marker"},
		{"gates", "list", "--campus", "校区"},
		{"sports", "types", "--sport", "secret-marker"},
		{"sports", "list", "--mode", "secret-marker"},
		{"sports", "list", "--query="},
		{"sports", "list", "--book"},
		{"dining", "list", "--id", "1"},
		{"dining", "guide", "--id", "1"},
		{"news", "recent", "--days", "0"},
		{"news", "recent", "--days", "91"},
		{"news", "recent", "--page", "2"},
		{"news", "recent", "--query", "secret-marker", "--url", "secret-marker"},
		{"news", "logistics", "--page", "0"},
		{"news", "logistics", "--since", "2026-02-30"},
		{"news", "logistics", "--since", "2026-09-10", "--before", "2026-09-01"},
		{"news", "logistics", "--query", "secret-marker", "--category", "notices"},
		{"dining", "guide", "--campus", "校区"},
		{"dining", "guide", "--query", "secret-marker", "extra"},
		{"dining", "index", "--id", "-1"},
		{"dining", "index", "--id", "secret-marker"},
		{"dining", "compare", "--id", "200"},
		{"dining", "compare", "--ids", "200"},
		{"dining", "compare", "--ids", "200,200"},
		{"dining", "compare", "--ids", "200,secret-marker"},
		{"dining", "compare", "--ids", "200,,700"},
		{"dining", "compare", "--ids", "100,200,300,400,500"},
		{"canvas", "discussions", "--unread"},
		{"canvas", "recent", "--course", "2"},
		{"canvas", "recent", "--days", "0"},
		{"canvas", "recent", "--days", "31"},
		{"canvas", "recent", "--start", "secret-marker"},
		{"canvas", "recent", "--limit", "51"},
		{"canvas", "discussions", "--course", "2", "--student", "secret-marker"},
		{"canvas", "announcements", "--course", "2", "--unread"},
		{"canvas", "folders"},
		{"canvas", "folders", "--course", "2", "--folder", "0"},
		{"canvas", "files", "--course", "2", "--folder", "secret-marker"},
		{"canvas", "download", "--course", "2", "--file", "5"},
		{"canvas", "download", "--course", "2", "--file", "5", "--assignment", "0", "--confirm-save"},
		{"canvas", "download", "--course", "2", "--file", "5", "--assignment", "3"},
		{"canvas", "download", "--course", "2", "--file", "0", "--confirm-save"},
		{"canvas", "download", "--file", "5", "--confirm-save"},
		{"canvas", "download", "--course", "2", "--file", "5", "--confirm-save", "--url", "secret-marker"},
		{"canvas", "download", "--course", "2", "--file", "5", "--confirm-save", "--path", "secret-marker"},
		{"canvas", "pages", "--course", "2", "--folder", "3"},
		{"canvas", "modules"},
		{"canvas", "syllabus"},
		{"canvas", "syllabus", "--course", "8", "--query", "secret-marker"},
		{"canvas", "groups", "--course", "0"},
		{"canvas", "groups", "--course", "1", "--student", "secret-marker"},
		{"canvas", "quizzes"},
		{"canvas", "quizzes", "--course", "0"},
		{"canvas", "quizzes", "--course", "1", "--limit", "51"},
		{"canvas", "quizzes", "--course", "1", "--student", "secret-marker"},
		{"canvas", "items", "--course", "8"},
		{"canvas", "pages", "--course", "8", "--module", "9"},
		{"canvas", "page", "--course", "8", "--slug", "https://secret-marker/"},
		{"canvas", "page", "--course", "8", "--slug", "review"},
		{"canvas", "assignment", "--course", "1"},
		{"canvas", "assignment", "--assignment", "1"},
		{"canvas", "assignment", "--course", "0", "--assignment", "2"},
		{"canvas", "assignment", "--course", "1", "--assignment", "0"},
		{"canvas", "assignment", "--course", "1", "--assignment", "2", "--include", "secret-marker"},
		{"canvas", "summary", "--course", "0"},
		{"canvas", "summary", "--course="},
		{"canvas", "summary", "--days", "7"},
		{"canvas", "summary", "--query", "secret-marker"},
		{"canvas", "summary", "123"},
		{"canvas", "deadlines", "--start", "2026-02-29"},
		{"canvas", "deadlines", "--days", "91"},
		{"canvas", "deadlines", "--submittable"},
		{"canvas", "missing", "--days", "5"},
		{"canvas", "missing", "--course", "0"},
		{"canvas", "assignments"},
		{"canvas", "grades"},
		{"canvas", "grades", "--course", "0"},
		{"canvas", "grades", "--course", "2", "--student", "secret-marker"},
		{"canvas", "grades", "--course", "2", "--limit", "51"},
		{"bus", "stops", "--direction", "secret-marker"},
		{"bus", "route", "--from", "secret-marker"},
		{"bus", "route", "--from", "四餐", "--to", "第四餐饮大楼"},
		{"bus", "route", "--direction", "顺时针", "--from", "包玉刚", "--to", "东上院"},
		{"bus", "timetable", "--direction", "逆时针"},
		{"bus", "timetable", "--id", "59"},
		{"bus", "guide", "--id", "1"},
		{"study", "rooms", "--page", "-1"},
		{"study", "rooms", "--building", "上院\nsecret-marker"},
		{"library", "notices", "--page", "0"},
		{"library", "hours", "--query", "secret-marker"},
		{"map", "search", "--query", "secret-marker", "--campus", "未知校区"},
		{"map", "place", "--id", "1e9"},
		{"lectures", "list", "--since", "2026-02-29"},
		{"career", "events", "--kind", "fair", "--when", "today"},
		{"career", "events", "--when", "2026-02-29"},
		{"career", "events", "--page", "0"},
		{"curriculum", "list", "--page", "0"},
		{"curriculum", "list", "--cohort", "2026-2027"},
		{"curriculum", "list", "--id", "secret-marker"},
		{"curriculum", "detail", "--id", "../me"},
		{"curriculum", "detail", "--id", "4E34A4CBEA26FFC1E065F8163EE1DCCC", "--page", "1"},
		{"curriculum", "courses", "--id", "4E34A4CBEA26FFC1E065F8163EE1DCCC", "--scope", "registered"},
		{"curriculum", "courses", "--query", "secret-marker"},
		{"curriculum", "minors", "--cohort", "all"},
		{"curriculum", "minors", "--code", "FX073"},
		{"curriculum", "minor", "--code", "FX073"},
		{"curriculum", "minor", "--cohort", "2025", "--code", "../secret-marker"},
		{"curriculum", "minor", "--cohort", "2025", "--code", "FX073", "--query", "secret-marker"},
		{"career", "jobs", "--kind", "online"},
		{"career", "jobs", "--when", "today"},
		{"career", "job", "--id", "../123"},
		{"career", "job", "--id", "123", "--query", "secret-marker"},
		{"career", "events", "--role", "secret-marker"},
		{"lectures", "read", "--id", "tg/20261201/32"},
		{"news", "list", "--category", "secret-marker"},
		{"news", "list", "--page", "-1"},
		{"news", "read", "--id", "https://secret-marker/"},
		{"graduate", "list", "--category", "secret-marker"},
		{"graduate", "list", "--page", "0"},
		{"graduate", "read", "--id", "../secret-marker"},
		{"graduate", "read", "--id", "Z3MzODU5", "--download"},
		{"graduate", "forms", "--page", "0"},
		{"graduate", "forms", "--category", "secret-marker"},
		{"graduate", "forms", "--topic", "secret-marker"},
		{"guides", "search", "--category", "degree"},
		{"guides", "notes", "--source", "wiki"},
		{"guides", "notes", "--category", "secret-marker"},
		{"guides", "notes", "--page", "0"},
		{"templates", "search", "--category", "secret-marker"},
		{"templates", "search", "--source", "secret-marker"},
		{"templates", "search", "--page", "0"},
		{"templates", "search", "--download"},
		{"jwc", "week", "--date", "secret-marker"},
		{"jwc", "week", "--date="},
		{"jwc", "week", "--page", "2"},
		{"jwc", "calendar", "--date", "2026-09-14"},
		{"jwc", "calendar", "--year="},
		{"jwc", "calendar", "--year", "secret-marker"},
		{"jwc", "calendar", "--year", "2026-2028"},
		{"jwc", "read", "--id", "info/1234/1234?secret-marker"},
		{"jwc", "list", "--category", "secret-marker"},
		{"login", "secret-marker"},
		{"login", "--password", "secret-marker"},
		{"login", "--stdin"},
		{"timetable", "--semester", "2026-2028-1"},
		{"timetable", "--today", "--week", "2"},
		{"timetable", "--week", "1", "--week", "2"},
		{"timetable", "--week", "1e1"},
		{"logout", "canvas", "--revoke"},
		{"canvas", "assignments", "--course", "1e2"},
		{"jcourse", "hot", "--period", "secret-marker"},
		{"jcourse", "hot", "--limit", "51"},
		{"jcourse", "mine"},
		{"jcourse", "mine", "--kind", "secret-marker"},
		{"jcourse", "mine", "--kind", "followed", "--semester", "2025-2026-1"},
		{"jcourse", "mine", "--kind", "enrolled", "--limit", "51"},
		{"jcourse", "trend"},
		{"jcourse", "trend", "--course", "0"},
		{"jcourse", "courses", "--query", "abc", "--teacher", "0"},
		{"jcourse", "filters", "--scope", "reviews"},
		{"jcourse", "filters", "--scope", "teachers", "--course", "4"},
		{"jcourse", "reviews", "--course", "8", "--rating", "6"},
		{"jcourse", "reviews", "--course", "8", "--followed"},
		{"jcourse", "feed", "--course", "8"},
		{"jcourse", "feed", "--order-by", "secret-marker"},
		{"jcourse", "review", "--id", "0"},
		{"jcourse", "filters", "--scope", "secret-marker"},
		{"jcourse", "courses", "--credit", "NaN"},
		{"jcourse", "courses", "--has-review", "secret-marker"},
		{"jcourse", "courses", "--categories", "core,,other"},
		{"jcourse", "courses", "--order-by", "rating_avg"},
		{"jcourse", "teachers", "--title", "--json"},
		{"mail", "search", "--limit", "51"},
		{"mail", "count", "--limit", "1"},
		{"mail", "count", "--page", "1"},
		{"mail", "count", "--before", "0001-01-01"},
		{"mail", "search", "--since", "0001-01-01"},
		{"mail", "count", "--since", "0000-10-15"},
		{"mail", "count", "--flagged", "--since", "2027-01-01", "--before", "2027-01-01"},
		{"mail", "download", "--id", "1-0123456789abcdef", "--part", "../../x"},
		{"mail", "download", "--id", "1-0123456789abcdef", "--part", "1.2", "--path", "secret-marker"},
	}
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

// The desktop, CLI and MCP share a catalog. Keep the copyable service ids
// and tool names in the same categories in the user-facing guide.
func TestReadmeMatchesToolCategories(t *testing.T) {
	doc, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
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
	catalog, err := services.SelectServices(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, service := range catalog {
		entries := sections[service.Group]
		if entries[string(service.ID)] == "" {
			t.Errorf("README %q missing service id %q", service.Group, service.ID)
		}
		for _, tool := range service.Tools {
			if row := entries[tool.Name]; row == "" {
				t.Errorf("README %q missing %s tool %q", service.Group, service.ID, tool.Name)
			} else if strings.HasPrefix(strings.TrimSpace(row), "|") && !strings.Contains(row, "`"+string(service.ID)+"`") {
				t.Errorf("README row for %s must list service %q", tool.Name, service.ID)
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
		Total    int                    `json:"total"`
		Services []services.ServiceMeta `json:"services"`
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
		_, login := core.ParseService(string(s.ID))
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

type examFixtureKeyring struct{ key []byte }

func (r *examFixtureKeyring) Get(_, _ string) ([]byte, error) {
	if r.key == nil {
		return nil, core.ErrSecretMissing
	}
	return r.key, nil
}
func (r *examFixtureKeyring) Set(_, _ string, b []byte) error { r.key = b; return nil }
func (r *examFixtureKeyring) Delete(_, _ string) error        { r.key = nil; return nil }

type examFixtureTransport func(*http.Request) (*http.Response, error)

func (f examFixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestGraduateExamsCLI(t *testing.T) {
	store := &core.Store{HomeDir: t.TempDir(), Keyring: &examFixtureKeyring{}}
	if err := store.SaveTeachingSession(t.Context(), &core.CookieJar{}); err != nil {
		t.Fatal(err)
	}
	svc := services.NewClient(store)
	svc.HTTP = &http.Client{Transport: examFixtureTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "yjs.sjtu.edu.cn" {
			t.Fatal("unexpected portal")
		}
		body := ""
		switch r.URL.Path {
		case "/gsapp/sys/wdksapp/*default/index.do":
			body = `<script>var pageMeta = {"models":[],"routes":{},"datas":{},"params":{"USERID":"fixture-owner","USERNAME":"private-name"}}; var userId = pageMeta.params.USERID;</script>`
		case "/gsapp/sys/wdksapp/modules/ksxxck/wdksxxcx.do":
			if r.Method != http.MethodPost || r.PostFormValue("pageNumber") != "2" {
				t.Fatal("unexpected exam request")
			}
			body = `{"code":"0","datas":{"wdksxxcx":{"totalSize":11,"pageNumber":2,"pageSize":10,"extParams":{"code":1,"totalPage":2},"rows":[{"KCMC":"课程甲","KCDM":"AA01","KSSJMS":"2026-12-14 13:00-15:00","JASMC":"个人考场","KSDDMS":"private-group","XH":"fixture-owner","XM":"private-name","XNXQDM":"202609","SFFBKSAP":1,"KSAPWID":"private-id"}]}}}`
		default:
			t.Fatal("unexpected route")
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	for _, extra := range [][]string{nil, {"--json"}} {
		args := append([]string{"exams", "--graduate", "--semester", "2026-2027-1", "--page", "2"}, extra...)
		code, out, stderr := runTestCLI(t, svc, args...)
		if code != 0 || stderr != "" || !strings.Contains(out, "个人考场") || !strings.Contains(out, "2026-12-14 13:00-15:00") || strings.Contains(out, "private") || strings.Contains(out, "fixture-owner") {
			t.Fatal("unexpected exam output", code, stderr)
		}
		if len(extra) > 0 && !json.Valid([]byte(out)) {
			t.Fatal("invalid JSON")
		}
	}
	if err := store.SaveTeachingSession(t.Context(), &core.CookieJar{Role: core.RoleGraduate}); err != nil {
		t.Fatal(err)
	}
	if code, out, stderr := runTestCLI(t, svc, "exams", "--semester", "2026-2027-1", "--page", "2"); code != 0 || !strings.Contains(out, "个人考场") {
		t.Fatal("unexpected default graduate exam result", code, stderr)
	}
	if code, _, stderr := runTestCLI(t, svc, "exams", "--export-ics"); code == 0 || !strings.Contains(stderr, "研究生考试暂不支持") {
		t.Fatal("unexpected graduate exam calendar result", code, stderr)
	}
}
