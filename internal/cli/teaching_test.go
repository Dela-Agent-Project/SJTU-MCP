package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
)

func TestTeachingRejectsInvalidFlagsWithoutLeakingSecrets(t *testing.T) {
	checkInvalidFlags(t, [][]string{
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
		{"timetable", "--semester", "2026-2028-1"},
		{"timetable", "--today", "--week", "2"},
		{"timetable", "--week", "1", "--week", "2"},
		{"timetable", "--week", "1e1"},
	})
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
