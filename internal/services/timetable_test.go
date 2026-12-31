package services

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

type rtFunc func(*http.Request) (*http.Response, error)

func (f rtFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func jsonResp(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": {"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestCurrentSemesterShanghaiTime(t *testing.T) {
	cases := []struct {
		iso  string
		want string
	}{
		{"2026-02-28T15:59:00Z", "2025-2026-1"},
		{"2026-02-28T16:00:00Z", "2025-2026-2"},
		{"2026-08-01T00:00:00Z", "2025-2026-3"},
		{"2026-09-01T00:00:00Z", "2026-2027-1"},
		{"2027-01-01T00:00:00Z", "2026-2027-1"},
	}
	for _, tc := range cases {
		ts, _ := time.Parse(time.RFC3339, tc.iso)
		if got := CurrentSemester(ts); got != tc.want {
			t.Errorf("CurrentSemester(%s) = %s, want %s", tc.iso, got, tc.want)
		}
	}
}

func TestFetchTimetableDateAcrossNewYearAndWeekFilters(t *testing.T) {
	first := `{"kbList":[],"zs":1,"rqazcList":[{"xqj":1,"rq":"2026-09-14"}]}`
	week16 := `{"kbList":[{"kcmc":"\u001b[31m高等数学\u001b[0m","kch":"MATH101","xqj":"5","jcs":"1-2","zcd":"1-16周","xm":"测试教师","xqmc":"闵行","cdmc":"东上院"}],"zs":16,"rqazcList":[{"xqj":5,"rq":"2027-01-01"}]}`
	responses := []*http.Response{jsonResp(200, first), jsonResp(200, week16)}
	httpClient := &http.Client{
		Transport: rtFunc(func(_ *http.Request) (*http.Response, error) {
			r := responses[0]
			responses = responses[1:]
			return r, nil
		}),
	}
	now, _ := time.Parse(time.RFC3339, "2026-09-20T16:30:00Z")
	tt, err := FetchTimetableWithJar(context.Background(), httpClient, &core.CookieJar{}, TimetableQuery{Date: "2027-01-01"}, now)
	if err != nil {
		t.Fatalf("FetchTimetableWithJar failed: %v", err)
	}
	if tt.Semester != "2026-2027-1" || tt.Week != 16 || tt.Weekday != 5 || len(tt.Items) != 1 {
		t.Fatalf("unexpected timetable: %+v", tt)
	}
	if tt.Items[0].CourseName != "高等数学" || tt.Items[0].Date != "2027-01-01" {
		t.Fatalf("unexpected item: %+v", tt.Items[0])
	}
	if !strings.Contains(FormatTimetable(tt), "高等数学") {
		t.Fatal("formatted timetable missing course name")
	}

	// Reject mixing date and week.
	if _, err := FetchTimetableWithJar(context.Background(), httpClient, &core.CookieJar{}, TimetableQuery{Date: "today", Week: 1}, now); !core.IsFailureCode(err, core.ErrUsage) {
		t.Fatalf("expected usage error when mixing date and week, got %v", err)
	}
}

func TestFetchTimetableRejectsInvalidPayloadAndWrongWeek(t *testing.T) {
	badBodies := []string{
		`<html>Maintenance</html>`,
		`{"kbList":null}`,
		`{"kbList":[{}]}`,
	}
	for _, body := range badBodies {
		httpClient := &http.Client{
			Transport: rtFunc(func(_ *http.Request) (*http.Response, error) {
				return jsonResp(200, body), nil
			}),
		}
		if _, err := FetchTimetableWithJar(context.Background(), httpClient, &core.CookieJar{}, TimetableQuery{Semester: "2026-2027-1"}, time.Now()); !core.IsFailureCode(err, core.ErrInvalidData) {
			t.Fatalf("expected invalid_data for %s, got %v", body, err)
		}
	}

	// Mismatched week number must return wrong_week.
	httpClient := &http.Client{
		Transport: rtFunc(func(_ *http.Request) (*http.Response, error) {
			return jsonResp(200, `{"kbList":[],"zs":3}`), nil
		}),
	}
	if _, err := FetchTimetableWithJar(context.Background(), httpClient, &core.CookieJar{}, TimetableQuery{Semester: "2026-2027-2", Week: 2}, time.Now()); !core.IsFailureCode(err, core.ErrWrongWeek) {
		t.Fatalf("expected wrong_week, got %v", err)
	}
}
