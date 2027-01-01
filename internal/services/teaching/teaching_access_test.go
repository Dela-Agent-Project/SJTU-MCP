package teaching

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
)

// This table describes the behavior of the released tools independently of
// their catalog. Exercise both the normal connection and an explicit override.
func TestTeachingToolAccess(t *testing.T) {
	const student, graduate, teacher = core.RoleStudent, core.RoleGraduate, core.RoleTeacher
	cases := []struct {
		tool     string
		roles    []string
		override bool
	}{
		{"get_sjtu_timetable", []string{student, graduate, teacher}, true},
		{"list_sjtu_free_periods", []string{student, graduate, teacher}, true},
		{"export_sjtu_timetable_calendar", []string{student, graduate, teacher}, true},
		{"exam_schedule", []string{student, graduate}, true},
		{"export_sjtu_exam_calendar", []string{student}, false},
		{"grades", []string{student}, false},
		{"grade_details", []string{student}, false},
		{"gpa", []string{student}, false},
		{"study_progress", []string{student}, false},
		{"training_plan", []string{student, teacher}, false},
		{"program_plans", []string{student, teacher}, false},
		{"download_plan", []string{student, teacher}, false},
		{"course_equivalences", []string{student, teacher}, false},
		{"offerings", []string{student, teacher}, false},
		{"syllabi", []string{student, teacher}, false},
		{"syllabus", []string{student, teacher}, false},
		{"teaching_progress", []string{student, teacher}, false},
		{"undeclared", nil, false},
	}
	for _, tc := range cases {
		if got := TeachingToolRoles(tc.tool); !slices.Equal(got, tc.roles) {
			t.Errorf("%s: advertised %v, want %v", tc.tool, got, tc.roles)
		}
		for _, role := range []string{student, graduate, teacher, "unknown"} {
			for _, override := range []bool{false, true} {
				want := role
				if !slices.Contains(tc.roles, role) || override && (!tc.override || role == teacher) {
					want = ""
				} else if override {
					want = graduate
				}
				got, err := teachingRoute(tc.tool, role, override)
				if got != want || want == "" && !core.IsFailureCode(err, core.ErrDenied) || want != "" && err != nil {
					t.Errorf("%s %s graduate=%t: got %q, %v, want %q", tc.tool, role, override, got, err, want)
				}
			}
		}
	}
}

func TestTeachingRouteUsesSavedLogin(t *testing.T) {
	ctx := t.Context()
	c := &Client{Session: account.Session{Store: &core.Store{HomeDir: t.TempDir(), Keyring: servicetest.NewKeyring()}, HTTP: core.NewManualHTTPClient(), Now: time.Now}}
	c.HTTP.Transport = servicetest.Transport(func(req *http.Request) (*http.Response, error) {
		t.Fatalf("unexpected network request %s", req.URL.Path)
		return nil, nil
	})
	// Legacy sessions default to undergraduate. A one-off query may change
	// the selected implementation, never the saved identity or its snapshot.
	if err := c.Store.SaveTeachingSession(ctx, &core.CookieJar{}); err != nil {
		t.Fatal(err)
	}
	for _, override := range []bool{true, false} {
		want := core.RoleStudent
		if override {
			want = core.RoleGraduate
		}
		route, err := withTeaching(ctx, c, "exam_schedule", override, func(s teachingSession) (string, error) {
			if s.jar.Role != core.RoleStudent {
				t.Fatalf("login changed to %q", s.jar.Role)
			}
			return s.route, nil
		})
		if err != nil || route != want {
			t.Fatalf("graduate=%t: got %q, %v", override, route, err)
		}
	}
	if _, err := withTeaching(ctx, c, "undeclared", false, func(s teachingSession) (string, error) {
		t.Fatal("entered handler for undeclared operation")
		return "", nil
	}); !core.IsFailureCode(err, core.ErrDenied) {
		t.Fatalf("undeclared operation: %v", err)
	}
	if _, err := FetchTimetableWithJar(ctx, c.HTTP, &core.CookieJar{Role: "unknown"}, TimetableQuery{}, time.Now()); !core.IsFailureCode(err, core.ErrDenied) {
		t.Fatalf("unknown role: %v", err)
	}
}
