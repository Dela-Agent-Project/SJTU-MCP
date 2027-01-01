package servicetest

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"unicode/utf8"

	ics "github.com/arran4/golang-ical"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
)

func ReadCalendarFile(t *testing.T, out *account.CalendarExport) (*ics.Calendar, string) {
	t.Helper()
	b, err := os.ReadFile(out.Path)
	if err != nil || filepath.Ext(out.Path) != ".ics" || !utf8.Valid(b) {
		t.Fatalf("calendar file: %v %v", out, err)
	}
	for _, line := range bytes.Split(b, []byte("\r\n")) {
		if len(line) > 75 || bytes.ContainsAny(line, "\r\n") {
			t.Fatalf("invalid folded line %q", line)
		}
	}
	cal, err := ics.ParseCalendar(bytes.NewReader(b))
	if err != nil || len(cal.Events()) != out.Events {
		t.Fatalf("round-trip: %v %v", cal, err)
	}
	return cal, string(b)
}
