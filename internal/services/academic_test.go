package services

import (
	"strings"
	"testing"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

func TestTeachingWeekCalendarBoundaries(t *testing.T) {
	now, _ := time.Parse(time.RFC3339, "2026-12-31T16:00:00Z")
	c := &Client{Now: func() time.Time { return now }}
	for _, tt := range []struct {
		date, semester, label string
		week                  int
		exam                  bool
	}{
		{"2025-09-15", "2025-2026-1", "秋季学期", 1, false},
		{"2026-01-04", "2025-2026-1", "秋季学期", 16, false},
		{"2026-01-05", "2025-2026-1", "秋季学期", 17, true},
		{"2026-01-19", "", "寒假", 0, false},
		{"2026-03-01", "", "寒假", 0, false},
		{"2026-03-02", "2025-2026-2", "春季学期", 1, false},
		{"2026-06-22", "2025-2026-2", "春季学期", 17, true},
		{"2026-07-05", "2025-2026-2", "春季学期", 18, true},
		{"2026-07-06", "2025-2026-3", "夏季学期", 1, false},
		{"2026-08-02", "2025-2026-3", "夏季学期", 4, false},
		{"2026-09-13", "", "暑假", 0, false},
		{"2026-09-14", "2026-2027-1", "秋季学期", 1, false},
		{"2027-01-03", "2026-2027-1", "秋季学期", 16, false},
		{"2027-01-04", "2026-2027-1", "秋季学期", 17, true},
		{"2027-01-17", "2026-2027-1", "秋季学期", 18, true},
		{"2027-01-18", "", "寒假", 0, false},
		{"2027-02-16", "", "寒假", 0, false},
		{"2027-02-17", "2026-2027-2", "春季学期", 1, false},
		{"2027-02-21", "2026-2027-2", "春季学期", 1, false},
		{"2027-02-22", "2026-2027-2", "春季学期", 2, false},
		{"2027-06-09", "2026-2027-2", "春季学期", 17, false},
		{"2027-06-10", "2026-2027-2", "春季学期", 17, true},
		{"2027-06-20", "2026-2027-2", "春季学期", 18, true},
		{"2027-06-21", "2026-2027-2", "春季学期", 0, true},
		{"2027-06-22", "2026-2027-2", "春季学期", 0, true},
		{"2027-06-23", "", "暑假（通识", 0, false},
		{"2027-07-20", "", "暑假（通识", 0, false},
		{"2027-07-21", "", "暑假（暑期课程", 0, false},
		{"2027-09-05", "", "暑假（暑期课程", 0, false},
	} {
		r, text, err := c.TeachingWeek(TeachingWeekQuery{Date: &tt.date})
		if err != nil || r.Semester != tt.semester || !strings.HasPrefix(r.Period, tt.label) || r.Week != tt.week || r.ExamPeriod != tt.exam || !strings.Contains(text, r.CalendarURL) || strings.Contains(text, "第 19 周") {
			t.Errorf("%s got %+v, %q, %v", tt.date, r, text, err)
		}
		if tt.semester != "" {
			d, _ := time.Parse(time.DateOnly, tt.date)
			if got := CurrentSemester(d); got != tt.semester {
				t.Errorf("%s got semester %s want %s", tt.date, got, tt.semester)
			}
		}
	}
	today, text, err := c.TeachingWeek(TeachingWeekQuery{})
	if err != nil || today.Date != "2027-01-01" || today.Weekday != 5 || today.Week != 16 || today.Holiday != "元旦" || !strings.Contains(text, break2027) {
		t.Fatal(today, text, err)
	}
	tomorrow, _, err := c.TeachingWeek(TeachingWeekQuery{Date: new("tomorrow")})
	if err != nil || tomorrow.Date != "2027-01-02" {
		t.Fatal(tomorrow, err)
	}
	for _, s := range []string{"2025-09-14", "2027-09-06", "2028-02-29"} {
		r, text, err := c.TeachingWeek(TeachingWeekQuery{Date: &s})
		if r != nil || text != "" || !core.IsFailureCode(err, core.ErrNotFound) || !strings.Contains(core.SafeFailure(err).Message, "calendar") {
			t.Fatal(r, text, err)
		}
	}
	for _, s := range []string{"", "2026-2-13", "2027-02-29", "yesterday", " 2026-09-14"} {
		if _, _, err := c.TeachingWeek(TeachingWeekQuery{Date: &s}); !core.IsFailureCode(err, core.ErrUsage) {
			t.Fatal(s, err)
		}
	}
}

func TestTeachingWeekHolidays(t *testing.T) {
	c := &Client{}
	for date, want := range map[string]string{
		"2026-04-03": "", "2026-04-04": "清明节", "2026-04-06": "清明节",
		"2026-04-07": "建校130周年校庆", "2026-04-08": "建校130周年校庆", "2026-04-09": "",
		"2027-04-08": "", "2027-06-08": "", "2027-06-09": "端午节", "2027-06-10": "",
		"2026-09-24": "", "2026-09-25": "中秋节", "2026-09-27": "中秋节", "2026-09-28": "",
		"2026-09-30": "", "2026-10-01": "国庆节", "2026-10-07": "国庆节", "2026-10-08": "",
		"2027-04-30": "", "2027-05-01": "劳动节", "2027-05-05": "劳动节", "2027-05-06": "",
	} {
		r, text, err := c.TeachingWeek(TeachingWeekQuery{Date: &date})
		if err != nil || r.Holiday != want || (want != "" && !strings.Contains(text, want+"放假")) {
			t.Fatalf("holiday %s: got %+v, want %s, %v", date, r, want, err)
		}
	}
}

func TestTeachingWeekAllPublishedDays(t *testing.T) {
	c := &Client{}
	makeups := map[string][2]int{
		"2025-09-28": {4, 2}, "2025-10-11": {4, 3}, "2026-01-04": {16, 5},
		"2026-04-11": {6, 2}, "2026-05-09": {10, 1}, "2026-09-20": {3, 5},
		"2026-10-10": {4, 2}, "2027-05-08": {12, 1},
	}
	days, holidays := 0, 0
	start, _ := time.Parse(time.DateOnly, "2025-09-15")
	end, _ := time.Parse(time.DateOnly, "2027-09-05")
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		date := d.Format(time.DateOnly)
		r, text, err := c.TeachingWeek(TeachingWeekQuery{Date: &date})
		if err != nil || r.Date != date || date < r.PeriodStart || date > r.PeriodEnd || r.Weekday != days%7+1 || r.CalendarURL == "" {
			t.Fatal(date, r, err)
		}
		days++
		if [2]int{r.MakeupWeek, r.MakeupWeekday} != makeups[date] || (r.MakeupWeek > 0 && (!strings.Contains(text, "课表执行") || r.Holiday != "")) {
			t.Fatal(r, text)
		}
		if (r.MakeupWeek > 0 || r.Holiday != "") != (r.NoticeURL != "") {
			t.Fatal(r)
		}
		if r.Holiday != "" {
			holidays++
		}
	}
	if days != 721 || holidays != 46 {
		t.Fatal(days, holidays)
	}
}
