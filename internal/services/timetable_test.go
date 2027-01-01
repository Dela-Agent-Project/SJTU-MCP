package services

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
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

func TestClassPeriodRanges(t *testing.T) {
	for raw, want := range map[string]PeriodBlock{"1": {1, 1, "08:00", "08:45"}, "第３－４节": {3, 4, "10:00", "11:40"}, "11-12节": {11, 12, "18:00", "19:40"}, "11 - 13": {11, 13, "18:00", "20:20"}} {
		if got, ok := parsePeriods(raw); !ok || got != want {
			t.Errorf("%s = %+v", raw, got)
		}
	}
	for _, raw := range []string{"", "0", "13", "12-13", "11-14", "10-13", "2-1", "1 2", "1,4", "1-2节 另排课"} {
		if _, ok := parsePeriods(raw); ok {
			t.Errorf("unexpected range %s", raw)
		}
	}
}

func TestSingleDayMakeupAndFreePeriodComparison(t *testing.T) {
	store := &core.Store{HomeDir: t.TempDir(), Keyring: newFakeRing()}
	login := func(token string) {
		t.Helper()
		if err := store.SaveTeachingSession(t.Context(), core.NewCookieJar([]core.CookieRecord{{Name: "sid", Value: token, Domain: "i.sjtu.edu.cn", Path: "/"}})); err != nil {
			t.Fatal(err)
		}
	}
	login("first")
	calls := 0
	mode := ""
	c := &Client{Store: store, Now: func() time.Time { return time.Date(2026, 9, 19, 16, 1, 0, 0, time.UTC) }, HTTP: &http.Client{Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		week, err := strconv.Atoi(r.PostFormValue("zs"))
		first := map[string]string{"2025/3": "2025-09-15", "2025/12": "2026-03-02", "2026/3": "2026-09-14", "2026/12": "2027-02-15"}[r.PostFormValue("xnm")+"/"+r.PostFormValue("xqm")]
		if err != nil || first == "" || r.URL.Host != "i.sjtu.edu.cn" {
			t.Fatal(r.URL, week, first)
		}
		monday, _ := time.Parse(time.DateOnly, first)
		monday = monday.AddDate(0, 0, (week-1)*7)
		if week == 3 && mode == "switch" {
			login("next")
		}
		if week == 3 && mode == "wrong" {
			monday = monday.AddDate(0, 0, 7)
		}
		var dates, classes []string
		for i := 1; i <= 7; i++ {
			dates = append(dates, fmt.Sprintf(`{"xqj":%d,"rq":"%s"}`, i, monday.AddDate(0, 0, i-1).Format(time.DateOnly)))
			period := "3-4节"
			if i >= 6 {
				period = "1-2节"
			}
			if week == 3 && mode == "unknown" {
				period = "待确认"
			}
			if week == 3 && mode == "empty" {
				continue
			}
			classes = append(classes, fmt.Sprintf(`{"xqj":%d,"kcmc":"private-%d","xm":"private-teacher","cdmc":"private-room","jc":"%s"}`, i, i, period))
		}
		return jsonResp(200, fmt.Sprintf(`{"zs":%d,"kbList":[%s],"rqazcList":[%s]}`, week, strings.Join(classes, ","), strings.Join(dates, ","))), nil
	})}}
	for date, ref := range map[string]string{"2025-09-28": "2025-10-07", "2025-10-11": "2025-10-08", "2026-01-04": "2026-01-02", "2026-04-11": "2026-04-07", "2026-05-09": "2026-05-04", "2026-09-20": "2026-10-02", "2026-10-10": "2026-10-06", "2027-05-08": "2027-05-03"} {
		p, err := c.FetchTimetable(t.Context(), TimetableQuery{Date: date})
		if err != nil || p.Adjustment == nil || p.Adjustment.ReferenceDate != ref || len(p.Adjustment.Items) != 1 || p.Adjustment.Items[0].Date != ref || len(p.Items) != 1 || p.Items[0].Date != date || !strings.Contains(FormatTimetable(p), "调课参考") || !strings.Contains(FormatTimetable(p), ref) {
			t.Fatal(date, p, err)
		}
	}
	calls = 0
	timetable, err := c.FetchTimetable(t.Context(), TimetableQuery{Date: "tomorrow"})
	if err != nil || timetable.Adjustment != nil || calls != 2 {
		t.Fatal(timetable, calls, err)
	}
	calls = 0
	timetable, err = c.FetchTimetable(t.Context(), TimetableQuery{Date: "2027-01-01"})
	if err != nil || calls != 2 || timetable.Adjustment == nil || timetable.Adjustment.URL != break2027 || len(timetable.Items) != 1 || len(timetable.Adjustment.Items) != 0 || !strings.Contains(FormatTimetable(timetable), "元旦放假") {
		t.Fatal(timetable, calls, err)
	}
	p, text, err := c.FreePeriods(t.Context(), FreePeriodsQuery{Date: "today"})
	raw, _ := json.Marshal(p)
	if err != nil || p.Scheduled != 1 || p.ReferenceScheduled == nil || *p.ReferenceScheduled != 1 || len(p.Items) != 1 || p.Items[0].First != 5 || p.Items[0].Last != 12 || !strings.Contains(text, break2026) || strings.Contains(string(raw)+text, "private") {
		t.Fatal(p, text, err)
	}
	mode = "empty"
	p, text, err = c.FreePeriods(t.Context(), FreePeriodsQuery{})
	if err != nil || p.ReferenceScheduled == nil || *p.ReferenceScheduled != 0 || !strings.Contains(text, "未返回参考日课程") {
		t.Fatal(p, text, err)
	}
	for _, tc := range []struct {
		mode string
		code core.FailureCode
	}{{"wrong", core.ErrWrongDate}, {"unknown", core.ErrInvalidData}, {"switch", core.ErrChanged}} {
		mode = tc.mode
		if p, _, err := c.FreePeriods(t.Context(), FreePeriodsQuery{}); !core.IsFailureCode(err, tc.code) || p != nil {
			t.Fatal(p, tc.mode, err)
		}
	}
}

func TestFreePeriodsShareTheConfirmedTimetableDate(t *testing.T) {
	store := &core.Store{HomeDir: t.TempDir(), Keyring: newFakeRing()}
	jar := core.NewCookieJar([]core.CookieRecord{{Name: "sid", Value: "fake", Domain: "i.sjtu.edu.cn", Path: "/"}})
	if err := store.SaveTeachingSession(t.Context(), jar); err != nil {
		t.Fatal(err)
	}
	const monday = `{"kbList":[],"zs":1,"rqazcList":[{"xqj":1,"rq":"2026-09-14"}]}`
	const rows = `{"kcmc":"private course","cdmc":"private room","xqj":5,"jc":"第1-2节"},{"kcmc":"b","xqj":5,"jc":"2-3节"},{"kcmc":"c","xqj":5,"jcs":"7"},{"kcmc":"d","xqj":5,"jc":"11-13节"},{"kcmc":"e","xqj":6,"jc":"待定"}`
	schedule := rows
	day := `{"xqj":5,"rq":"2027-01-01"}`
	c := &Client{Store: store, Now: func() time.Time { return time.Date(2026, 12, 31, 16, 1, 0, 0, time.UTC) }, HTTP: &http.Client{Transport: rtFunc(func(req *http.Request) (*http.Response, error) {
		if req.Method != http.MethodPost || req.URL.Host != "i.sjtu.edu.cn" || req.ParseForm() != nil {
			t.Fatal(req.URL)
		}
		if req.PostForm.Get("zs") == "1" {
			return jsonResp(200, monday), nil
		}
		if req.PostForm.Get("zs") != "16" {
			t.Fatal(req.PostForm.Get("zs"))
		}
		return jsonResp(200, `{"kbList":[`+schedule+`],"zs":16,"rqazcList":[`+day+`]}`), nil
	})}}
	p, text, err := c.FreePeriods(t.Context(), FreePeriodsQuery{})
	raw, _ := json.Marshal(p)
	if err != nil || p.Date != "2027-01-01" || p.Week != 16 || p.Scheduled != 4 || len(p.Items) != 2 || strings.Contains(text+string(raw), "private") ||
		p.Items[0] != (PeriodBlock{4, 6, "10:55", "13:40"}) || p.Items[1] != (PeriodBlock{8, 10, "14:55", "17:40"}) {
		t.Fatal(p, text, err)
	}
	schedule = `{"kcmc":"a","xqj":5,"jc":"未确认"}`
	if _, _, err := c.FreePeriods(t.Context(), FreePeriodsQuery{}); !core.IsFailureCode(err, core.ErrInvalidData) {
		t.Fatal(err)
	}
	schedule = ""
	if p, _, err = c.FreePeriods(t.Context(), FreePeriodsQuery{}); err != nil || p.Scheduled != 0 || len(p.Items) != 1 || p.Items[0].Last != 12 || !strings.Contains(p.Note, "核对学期") {
		t.Fatal(p, err)
	}
	schedule = `{"kcmc":"a","xqj":5,"jc":"1-12节"}`
	if p, text, err = c.FreePeriods(t.Context(), FreePeriodsQuery{}); err != nil || len(p.Items) != 0 || !strings.Contains(text, "均已排课") {
		t.Fatal(p, text, err)
	}
	day = `{"xqj":6,"rq":"2027-01-01"}`
	if _, _, err := c.FreePeriods(t.Context(), FreePeriodsQuery{}); !core.IsFailureCode(err, core.ErrWrongDate) {
		t.Fatal(err)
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

func TestRelativeWeekWithMidweekTermStart(t *testing.T) {
	for _, tc := range []struct{ today, week, term, expected, code string }{
		{"2027-02-08", "next", "", "2026-2027-2", "12"},
		{"2027-02-09", "next", "", "2026-2027-2", "12"},
		{"2027-02-15", "current", "", "2026-2027-2", "12"},
		{"2027-02-16", "current", "", "2026-2027-2", "12"},
		{"2027-02-16", "current", "2026-2027-1", "2026-2027-1", "3"},
	} {
		httpClient := &http.Client{Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
			if err := r.ParseForm(); err != nil || r.PostForm.Get("xqm") != tc.code || r.PostForm.Get("xnm") != "2026" || r.PostForm.Get("zs") != "1" {
				t.Fatalf("unexpected term for %+v, got %s", tc, r.PostForm.Encode())
			}
			return jsonResp(200, `{"kbList":[{"kcmc":"测试课程","xqj":"3","jcs":"1-2"}],"zs":1,"rqazcList":[{"xqj":1,"rq":"2027-02-15"},{"xqj":2,"rq":"2027-02-16"},{"xqj":3,"rq":"2027-02-17"}]}`), nil
		})}
		now, _ := time.Parse(time.DateOnly, tc.today)
		got, err := FetchTimetableWithJar(t.Context(), httpClient, &core.CookieJar{}, TimetableQuery{Semester: tc.term, Week: tc.week}, now)
		if err != nil || got.Semester != tc.expected || got.Week != 1 || len(got.Items) != 1 || got.Items[0].Date != "2027-02-17" {
			t.Fatalf("relative week %+v: got %+v error %v", tc, got, err)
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
	if !strings.Contains(FormatTimetable(tt), "高等数学") || !strings.Contains(FormatTimetable(tt), "08:00–09:40") || tt.Items[0].EndTime != "09:40" {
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

func TestGraduateTimetableFiltersAndCalendar(t *testing.T) {
	ctx := t.Context()
	store := &core.Store{HomeDir: t.TempDir(), Keyring: newFakeRing()}
	if err := store.SaveTeachingSession(ctx, &core.CookieJar{}); err != nil {
		t.Fatal(err)
	}
	const schedule = `{"code":"0","datas":{"xspkjgcx":{"rows":[
		{"BJDM":"A","XQ":5,"KSJCDM":"4","JSJCDM":"4","ZCBH":"10100","JASMC":"上院","XH":"private"},
		{"BJDM":"A","XQ":"5","KSJCDM":3,"JSJCDM":3,"ZCBH":"10100","JASMC":"上院"},
		{"BJDM":"A","XQ":5,"KSJCDM":5,"JSJCDM":5,"ZCBH":"10100","JASMC":"东上院"},
		{"BJDM":"A","XQ":5,"KSJCDM":7,"JSJCDM":8,"ZCBH":"10100","JASMC":"上院"},
		{"BJDM":"A","XQ":2,"KSJCDM":1,"JSJCDM":2,"ZCBH":"01000","JASMC":"上院"},
		{"BJDM":"B","XQ":5,"KSJCDM":3,"JSJCDM":4,"ZCBH":"00100","JSXM":"乙老师","KCMC":"课程乙"},
		{"BJDM":"C","KCMC":"未排课","XQ":null,"KSJCDM":null,"JSJCDM":null}
	]}}}`
	const courses = `{"code":0,"datas":{"xsjxrwcx":{"totalSize":"2","rows":[
		{"BJDM":"A","KCMC":"课程甲","KCDM":"CS01","BJMC":"甲班","RKJS":"甲老师","XQDM_DISPLAY":"闵行","SCSKRQ":"2026-09-18 00:00:00"},
		{"BJDM":"B","SCSKRQ":"2026-10-02","WID":"private"}
	]}}}`
	body, meta := schedule, courses
	c := &Client{Store: store, Now: func() time.Time { return time.Date(2026, 9, 17, 16, 1, 0, 0, time.UTC) }, HTTP: &http.Client{Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "yjs.sjtu.edu.cn" {
			t.Fatal("unexpected portal", r.URL.Host)
		}
		if r.Method == http.MethodGet {
			return jsonResp(200, "portal"), nil
		}
		if r.PostFormValue("XNXQDM") != "202609" {
			t.Fatal(r.PostForm)
		}
		switch r.URL.Path {
		case "/gsapp/sys/wdkbapp/modules/xskcb/xspkjgcx.do":
			return jsonResp(200, body), nil
		case "/gsapp/sys/wdkbapp/modules/xskcb/xsjxrwcx.do":
			return jsonResp(200, meta), nil
		}
		t.Fatal(r.URL)
		return nil, nil
	})}}
	tt, err := c.FetchTimetable(ctx, TimetableQuery{Graduate: true, Date: "today"})
	if err != nil || !tt.Graduate || tt.Week != 1 || tt.Weekday != 5 || len(tt.Items) != 3 || tt.Date != "2026-09-18" {
		t.Fatal(tt, err)
	}
	first := tt.Items[0]
	if first.Periods != "3-4节" || first.StartTime != "10:00" || first.EndTime != "11:40" || first.Teacher != "甲老师" || first.Campus != "闵行" || tt.Items[1].Classroom != "东上院" || tt.Items[2].Periods != "7-8节" {
		t.Fatal(tt.Items)
	}
	tt, err = c.FetchTimetable(ctx, TimetableQuery{Graduate: true, Week: "next", Weekday: 2})
	if err != nil || tt.Week != 2 || len(tt.Items) != 1 || tt.Items[0].Date != "2026-09-22" {
		t.Fatal(tt, err)
	}
	tt, err = c.FetchTimetable(ctx, TimetableQuery{Graduate: true, Date: "2026-09-20"})
	if err != nil || len(tt.Items) != 0 || tt.Adjustment == nil || len(tt.Adjustment.Items) != 4 || tt.Adjustment.ReferenceDate != "2026-10-02" {
		t.Fatal(tt, err)
	}
	raw, _ := json.Marshal(tt)
	if text := FormatTimetable(tt); strings.Contains(text+string(raw), "private") || !strings.Contains(text, "课程乙") || strings.Contains(text, "本科") {
		t.Fatal(text, string(raw))
	}
	free, text, err := c.FreePeriods(ctx, FreePeriodsQuery{Graduate: true, Date: "2026-09-20"})
	if err != nil || !free.Graduate || len(free.Items) != 3 || free.Items[0].Last != 2 || free.Items[1].First != 6 || free.Items[2].First != 9 || strings.Contains(text, "课程甲") {
		t.Fatal(free, text, err)
	}
	for week, count := range map[any]int{"all": 8, 3: 4, "current": 3} {
		out, _, err := c.ExportTimetableCalendar(ctx, TimetableCalendarQuery{Graduate: true, Week: week, ConfirmSave: true})
		if err != nil || out.Events != count {
			t.Fatal(week, out, err)
		}
		_, file := readCalendarFile(t, out)
		if strings.Contains(file, "private") || week == "all" && (!strings.Contains(file, "20261002T020000Z") || strings.Contains(file, "20260925T020000Z")) {
			t.Fatal(file)
		}
	}
	if err := c.ConnectTeaching(ctx, &core.CookieJar{Role: core.RoleGraduate}); err != nil {
		t.Fatal(err)
	}
	if tt, err := c.FetchTimetable(ctx, TimetableQuery{Date: "today"}); err != nil || !tt.Graduate || len(tt.Items) != 3 {
		t.Fatal(tt, err)
	}
	if defaults, _, err := c.FreePeriods(ctx, FreePeriodsQuery{Date: "2026-09-20"}); err != nil || !defaults.Graduate || len(defaults.Items) != len(free.Items) {
		t.Fatal(defaults, err)
	}
	if out, _, err := c.ExportTimetableCalendar(ctx, TimetableCalendarQuery{Week: "all", ConfirmSave: true}); err != nil || out.Events != 8 {
		t.Fatal(out, err)
	}
	meta = strings.Replace(courses, "2026-10-02", "2026-10-09", 1)
	if _, err := c.FetchTimetable(ctx, TimetableQuery{Graduate: true, Date: "today"}); !core.IsFailureCode(err, core.ErrWrongDate) {
		t.Fatal(err)
	}
	if _, _, err := c.ExportTimetableCalendar(ctx, TimetableCalendarQuery{Graduate: true, Week: "all", ConfirmSave: true}); !core.IsFailureCode(err, core.ErrWrongDate) {
		t.Fatal(err)
	}
	tt, err = c.FetchTimetable(ctx, TimetableQuery{Graduate: true, Week: 1})
	if err != nil || len(tt.Items) != 3 || tt.Items[0].Date != "" {
		t.Fatal(tt, err)
	}
	for _, body = range []string{
		`{"code":1,"msg":"private"}`, `{"code":0,"datas":{"xspkjgcx":{"rows":null}}}`,
		strings.Replace(schedule, "10100", "0x01", 1),
		strings.Replace(schedule, `"XQ":5`, `"XNXQDM":"202602","XQ":5`, 1),
	} {
		if tt, err := c.FetchTimetable(ctx, TimetableQuery{Graduate: true}); tt != nil || !core.IsFailureCode(err, core.ErrInvalidData) || strings.Contains(err.Error(), "private") {
			t.Fatal(tt, err)
		}
	}
}

func TestGraduateTermsAndAccountChange(t *testing.T) {
	ctx := t.Context()
	store := &core.Store{HomeDir: t.TempDir(), Keyring: newFakeRing()}
	login := func() {
		t.Helper()
		if err := store.SaveTeachingSession(ctx, &core.CookieJar{}); err != nil {
			t.Fatal(err)
		}
	}
	login()
	for _, tc := range []struct {
		semester, term string
		switchAccount  bool
	}{
		{"2026-2027-2", "202702", false}, {"2026-2027-3", "202706", false}, {"2026-2027-1", "202609", true},
	} {
		c := &Client{Store: store, HTTP: &http.Client{Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
			if r.Method == http.MethodGet {
				return jsonResp(200, "portal"), nil
			}
			if r.PostFormValue("XNXQDM") != tc.term {
				t.Fatal(r.PostForm)
			}
			if strings.HasSuffix(r.URL.Path, "xspkjgcx.do") {
				return jsonResp(200, `{"code":0,"datas":{"xspkjgcx":{"rows":[{"BJDM":"a","KCMC":"课程甲","XQ":2,"KSJCDM":1,"JSJCDM":2,"ZCBH":"011101"}]}}}`), nil
			}
			if tc.switchAccount {
				login()
			}
			return jsonResp(200, `{"code":0,"datas":{"xsjxrwcx":{"rows":[]}}}`), nil
		})}}
		tt, err := c.FetchTimetable(ctx, TimetableQuery{Graduate: true, Semester: tc.semester})
		if tc.switchAccount {
			if tt != nil || !core.IsFailureCode(err, core.ErrChanged) {
				t.Fatal(tt, err)
			}
		} else if err != nil || len(tt.Items) != 1 || tt.Items[0].Weeks != "2-4,6周" || tt.Items[0].Date != "" {
			t.Fatal(tt, err)
		}
	}
}
