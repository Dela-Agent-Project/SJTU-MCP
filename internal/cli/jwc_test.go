package cli

import (
	"encoding/json"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/jwc"
)

func TestJWCRejectsInvalidFlagsWithoutLeakingSecrets(t *testing.T) {
	checkInvalidFlags(t, [][]string{
		{"jwc", "week", "--date", "secret-marker"},
		{"jwc", "week", "--date="},
		{"jwc", "week", "--page", "2"},
		{"jwc", "calendar", "--date", "2026-09-14"},
		{"jwc", "calendar", "--year="},
		{"jwc", "calendar", "--year", "secret-marker"},
		{"jwc", "calendar", "--year", "2026-2028"},
		{"jwc", "read", "--id", "info/1234/1234?secret-marker"},
		{"jwc", "list", "--category", "secret-marker"},
	})
}

func TestAcademicCalendarCLI(t *testing.T) {
	svc := services.NewClient(&core.Store{HomeDir: t.TempDir()})
	for _, year := range []string{"2025-2026", "2026-2027"} {
		code, out, stderr := runTestCLI(t, svc, "jwc", "calendar", "--year", year, "--json")
		var calendar jwc.AcademicCalendar
		if code != 0 || stderr != "" || json.Unmarshal([]byte(out), &calendar) != nil || calendar.AcademicYear != year || len(calendar.Items) == 0 {
			t.Fatal(year, code, out, stderr)
		}
	}
}
