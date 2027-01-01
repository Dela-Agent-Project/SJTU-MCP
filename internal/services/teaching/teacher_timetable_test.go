package teaching

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

func teacherClient(t *testing.T, body string) *Client {
	t.Helper()
	c := &Client{Session: account.Session{Store: &core.Store{HomeDir: t.TempDir(), Keyring: servicetest.NewKeyring()}, HTTP: core.NewManualHTTPClient(), Now: time.Now}}
	if err := c.Store.SaveTeachingSession(t.Context(), &core.CookieJar{Role: core.RoleTeacher}); err != nil {
		t.Fatal(err)
	}
	c.Now = func() time.Time { return time.Date(2026, 9, 19, 16, 1, 0, 0, time.UTC) }
	c.HTTP.Transport = servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodPost || r.URL.String() != core.TeachingOrigin+"/kbcx/jskbcx_cxJsKb1.html?gnmkdm=N2150" ||
			r.Referer() != core.TeachingOrigin+"/kbcx/jskbcx_cxJskbcxIndex.html?gnmkdm=N2150" ||
			r.ParseForm() != nil || len(r.PostForm) != 4 || r.PostForm.Get("kzlx") != "ck" || r.PostForm.Get("djsktkb") != "0" ||
			!r.PostForm.Has("xnm") || !r.PostForm.Has("xqm") {
			t.Fatalf("unexpected teacher timetable request %s %s %v", r.Method, r.URL, r.PostForm)
		}
		return servicetest.JSON(200, body), nil
	})
	return c
}

func TestTeacherTimetableAndAdjustments(t *testing.T) {
	ctx := t.Context()
	c := teacherClient(t, `{"jsxx":{"JGH":"private"},"kbList":[
        {"kcmc":"课程甲","xqj":"7","jc":"1-2节","zcd":"1周","xm":"甲老师"},
        {"kcmc":"课程乙","xqj":5,"jcs":"3-4","zcd":"1-5周（单）","kch":"TEST01","jxbmc":"一班","jsxm":"private|乙老师(private)","xm":"private","xqmc":"闵行","cdmc":"测试楼","xf":2,"xnm":"2026","xqm":"3","jgh":"private","userModel":{"id":"private"}},
        {"kcmc":"课程丙","xqj":5,"jc":"5-6节","zcd":"2,4周"}],
        "sjkList":[{"qtkcgs":"课程实践/2-3周/private"}]}`)
	tt, err := c.FetchTimetable(ctx, TimetableQuery{})
	if err != nil || !tt.Teacher || tt.Graduate || len(tt.Items) != 3 || len(tt.Practice) != 1 ||
		tt.Practice[0].CourseName != "课程实践" || tt.Practice[0].Weeks != "2-3周" {
		t.Fatal(tt, err)
	}
	item := tt.Items[0]
	if item.CourseName != "课程乙" || item.Teacher != "乙老师" || item.CourseCode != "TEST01" || item.Credits != "2" ||
		item.StartTime != "10:00" || item.EndTime != "11:40" || item.Campus != "闵行" || item.Classroom != "测试楼" || item.Date != "" {
		t.Fatal(item)
	}
	b, _ := json.Marshal(tt)
	if strings.Contains(string(b)+FormatTimetable(tt), "private") || !strings.Contains(FormatTimetable(tt), "一班") {
		t.Fatal(string(b))
	}
	next, err := c.FetchTimetable(ctx, TimetableQuery{Week: "next"})
	if err != nil || next.Week != 2 || len(next.Items) != 1 || next.Items[0].CourseName != "课程丙" || next.Items[0].Date != "2026-09-25" || len(next.Practice) != 1 {
		t.Fatal(next, err)
	}
	tt, err = c.FetchTimetable(ctx, TimetableQuery{Date: "today"})
	if err != nil || tt.Date != "2026-09-20" || len(tt.Items) != 1 || tt.Items[0].Teacher != "甲老师" ||
		tt.Adjustment == nil || len(tt.Adjustment.Items) != 1 || tt.Adjustment.Items[0].Date != "2026-10-02" ||
		len(tt.Practice) != 0 || strings.Count(FormatTimetable(tt), "教师授课课表") != 2 {
		t.Fatal(tt, err)
	}
	free, text, err := c.FreePeriods(ctx, FreePeriodsQuery{})
	if err != nil || !free.Teacher || free.Scheduled != 1 || free.ReferenceScheduled == nil || *free.ReferenceScheduled != 1 ||
		len(free.Items) != 1 || free.Items[0].First != 5 || strings.Contains(text, "课程乙") || strings.Contains(text, "测试楼") {
		t.Fatal(free, text, err)
	}
	cal, _, err := c.ExportTimetableCalendar(ctx, TimetableCalendarQuery{Week: "all", ConfirmSave: true})
	if err != nil || cal.Events != 6 || !strings.HasSuffix(filepath.Base(cal.Path), "teacher-timetable-2026-2027-1.ics") {
		t.Fatal(cal, err)
	}
	_, raw := servicetest.ReadCalendarFile(t, cal)
	if !strings.Contains(raw, "DTSTART:20261002T020000Z") || strings.Contains(raw, "private") || strings.Contains(raw, "课程实践") {
		t.Fatal(raw)
	}
}

func TestTeacherTimetableDateBoundaries(t *testing.T) {
	ctx := t.Context()
	c := teacherClient(t, `{"kbList":[{"kcmc":"测试","xqj":3,"jc":"1-2","zcd":"1-2周","xqm":12}]}`)
	c.Now = func() time.Time { return time.Date(2027, 2, 15, 9, 0, 0, 0, shared.Shanghai) }
	tt, err := c.FetchTimetable(ctx, TimetableQuery{Week: "current", Weekday: 3})
	if err != nil || tt.Semester != "2026-2027-2" || tt.Week != 1 || len(tt.Items) != 1 || tt.Items[0].Date != "2027-02-17" {
		t.Fatal(tt, err)
	}
	for _, date := range []string{"2027-02-15", "2027-06-21", "2027-06-23", "2028-09-19"} {
		if _, err := c.FetchTimetable(ctx, TimetableQuery{Date: date, Semester: "2026-2027-2"}); !core.IsFailureCode(err, core.ErrWrongDate) {
			t.Fatal(date, err)
		}
	}
	for _, term := range []string{"2026-2027-2", "2028-2029-1"} {
		c := teacherClient(t, `{"kbList":[{"kcmc":"测试","xqj":1,"jc":"1-2","zcd":"1,19周"}]}`)
		for _, w := range []int{1, 19} {
			tt, err := c.FetchTimetable(ctx, TimetableQuery{Week: w, Semester: term})
			if err != nil || len(tt.Items) != 1 || tt.Items[0].Date != "" {
				t.Fatal(tt, err)
			}
		}
		for _, week := range []any{1, 19, "all"} {
			if _, _, err := c.ExportTimetableCalendar(ctx, TimetableCalendarQuery{Semester: term, Week: week, ConfirmSave: true}); !core.IsFailureCode(err, core.ErrWrongDate) {
				t.Fatal(term, week, err)
			}
		}
		if _, err := os.Stat(filepath.Join(c.Store.HomeDir, "downloads")); !os.IsNotExist(err) {
			t.Fatalf("unexpected downloads directory: %v", err)
		}
	}
}

func TestTeacherTimetableFailsClosed(t *testing.T) {
	for _, body := range []string{
		`{}`, `{"kbList":null}`, `{"kbList":[null]}`,
		`{"kbList":[{"kcmc":"测试","xqj":8}]}`,
		`{"kbList":[{"kcmc":"测试","xqj":1,"xqm":"12","zcd":"1周"}]}`,
		`{"kbList":[{"kcmc":"测试","xqj":1,"zcd":"待定"}]}`,
		`{"kbList":[],"sjkList":[{"kcmc":"实践","xnm":"2025","qsjsz":"1周"}]}`,
	} {
		c := teacherClient(t, body)
		if _, err := c.FetchTimetable(t.Context(), TimetableQuery{Week: 1}); !core.IsFailureCode(err, core.ErrInvalidData) {
			t.Fatal(body, err)
		}
	}
	c := teacherClient(t, `{"kbList":[]}`)
	tt, err := c.FetchTimetable(t.Context(), TimetableQuery{})
	if err != nil || tt.Items == nil || len(tt.Items) != 0 || tt.Practice == nil || !tt.Teacher {
		t.Fatal(tt, err)
	}
	c.HTTP.Transport = servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		return servicetest.JSON(403, "private"), nil
	})
	if _, err := c.FetchTimetable(t.Context(), TimetableQuery{}); !core.IsFailureCode(err, core.ErrDenied) || strings.Contains(err.Error(), "private") {
		t.Fatal(err)
	}
}
