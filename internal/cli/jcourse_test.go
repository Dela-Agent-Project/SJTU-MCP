package cli

import (
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
)

func TestJCourseRejectsInvalidFlagsWithoutLeakingSecrets(t *testing.T) {
	checkInvalidFlags(t, [][]string{
		{"jcourse", "hot", "--period", "secret-marker"},
		{"jcourse", "hot", "--limit", "51"},
		{"jcourse", "mine"},
		{"jcourse", "my-reviews", "--course", "8"},
		{"jcourse", "my-reviews", "--followed"},
		{"jcourse", "my-reviews", "--rating", "6"},
		{"jcourse", "my-reviews", "--order-by", "secret-marker"},
		{"jcourse", "points", "--user", "secret-marker"},
		{"jcourse", "points", "--limit", "51"},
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
		{"jcourse", "teacher"},
		{"jcourse", "teacher", "--teacher", "0"},
		{"jcourse", "teacher", "--teacher", "17", "--extra", "x"},
		{"jcourse", "announcements", "extra"},
		{"jcourse", "announcements", "--page", "1"},
	})
}

func TestJCourseCombinedFiltersReachLogin(t *testing.T) {
	svc := services.NewClient(&core.Store{HomeDir: t.TempDir()})
	code, out, errOut := runTestCLI(t, svc, "jcourse", "courses", "--query", "abc", "--teacher", "23", "--credit", "2.5", "--categories", "CORE,ELECTIVE", "--years", "2025,2026", "--has-review", "false", "--ascend")
	if code != 1 || !strings.Contains(out+errOut, "login jcourse") {
		t.Fatal(code, out, errOut)
	}
	for _, args := range [][]string{
		{"jcourse", "teacher", "--teacher", "17"},
		{"jcourse", "teacher", "--teacher", "17", "--json"},
		{"jcourse", "announcements"},
		{"jcourse", "announcements", "--json"},
	} {
		code, out, errOut = runTestCLI(t, svc, args...)
		if code != 1 || !strings.Contains(out+errOut, "login jcourse") {
			t.Fatal(args, code, out, errOut)
		}
	}
}
