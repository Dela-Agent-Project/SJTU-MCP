package services

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	ics "github.com/arran4/golang-ical"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

func TestCalendarWeekExpressions(t *testing.T) {
	for raw, want := range map[string][]int{
		"1-4,6-8周(单)":                {1, 3, 7},
		"1-4周,6-8周(单)":               {1, 2, 3, 4, 7},
		"1-4,6-8周(单),9-12,14-16周(双)": {1, 3, 7, 10, 12, 14, 16},
		"1-4周":                       {1, 2, 3, 4},
		"1,3、5，7周":                   {1, 3, 5, 7},
		"1-4,4-6周":                   {1, 2, 3, 4, 5, 6},
		"1-4周（单）, １４-１６周(双)":         {1, 3, 14, 16},
		"1-8周(单),2-6周(双)":            {1, 2, 3, 4, 5, 6, 7},
	} {
		if got, err := calendarWeeks(raw); err != nil || !slices.Equal(got, want) {
			t.Errorf("%s got %v, %v", raw, got, err)
		}
	}
	for _, v := range []string{"", "1-3周,", "单周", "1-31", "2-1周", "0", "1周(双)", "1周 调至2周", "1,3-4周()"} {
		if _, err := calendarWeeks(v); err == nil {
			t.Errorf("unexpected valid weeks: %q", v)
		}
	}
}

func readCalendarFile(t *testing.T, out *CalendarExport) (*ics.Calendar, string) {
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

func TestExamCalendarRequiresConfirmationAndCompletePages(t *testing.T) {
	store := &core.Store{HomeDir: t.TempDir(), Keyring: newFakeRing()}
	ctx := t.Context()
	login := func(value string) {
		t.Helper()
		if err := store.SaveTeachingSession(ctx, core.NewCookieJar([]core.CookieRecord{{Name: "sid", Value: value, Domain: "i.sjtu.edu.cn", Path: "/"}})); err != nil {
			t.Fatal(err)
		}
	}
	login("private-marker")
	const first = `{"totalPage":2,"totalResult":3,"items":[{"kcmc":"高数\r\nATTENDEE:n","jxbmc":"private-marker","xh":"private-marker","kssj":"2027-01-12(08:00-10:00)","cdxqmc":"闵行","cdmc":"上院111"},{"kcmc":"未排项目","kssj":"待定"}]}`
	const last = `{"totalPage":2,"totalResult":3,"items":[{"ksmc":"数据结构","xnmc":"2026-2027","xqmmc":"1","xqmc":"徐汇","cdmc":"未公布","kssj":"2027-01-12 （１３：１０～１５：１０）","zwh":"private-marker"}]}`
	page1, page2 := first, last
	calls := 0
	switched := false
	c := &Client{Store: store, Now: func() time.Time { return time.Date(2026, 12, 31, 15, 59, 0, 0, time.UTC) }, HTTP: &http.Client{Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != "POST" || r.URL.Host != "i.sjtu.edu.cn" || r.URL.RequestURI() != examPath || r.PostFormValue("queryModel.showCount") != "30" || r.PostFormValue("xnm") != "2026" || r.PostFormValue("xqm") != "3" {
			t.Fatal(r.Method, r.URL)
		}
		switch r.PostFormValue("queryModel.currentPage") {
		case "1":
			return jsonResp(200, page1), nil
		case "2":
			if switched {
				login("new")
			}
			return jsonResp(200, page2), nil
		default:
			t.Fatal("unexpected page")
			return nil, nil
		}
	})}}
	for _, q := range []ExamCalendarQuery{{}, {Semester: "bad", ConfirmSave: true}, {Semester: "2026-2028-1", ConfirmSave: true}} {
		if _, _, err := c.ExportExamCalendar(ctx, q); !core.IsFailureCode(err, core.ErrUsage) || calls != 0 {
			t.Fatal(q, calls, err)
		}
	}
	q := ExamCalendarQuery{ConfirmSave: true}
	out, text, err := c.ExportExamCalendar(ctx, q)
	if err != nil || calls != 2 || out.Events != 2 || !strings.Contains(text, "1 条时间待定") || !strings.Contains(text, "1 条缺考场") || strings.Contains(text, "数据结构") || strings.Contains(text, "上院111") {
		t.Fatal(out, text, err)
	}
	cal, raw := readCalendarFile(t, out)
	if !strings.Contains(raw, "LOCATION:徐汇") || strings.Contains(raw, "未公布") {
		t.Fatal(raw)
	}
	if strings.Contains(raw, "private-marker") || strings.Contains(raw, "未排项目") || strings.Contains(raw, "\nATTENDEE:") || strings.Count(raw, "CLASS:PRIVATE") != 2 || !strings.Contains(raw, "DTSTART:20270112T000000Z") || !strings.Contains(raw, "DTEND:20270112T020000Z") || !strings.Contains(raw, "DTSTART:20270112T051000Z") || !strings.Contains(raw, "DTEND:20270112T071000Z") || !strings.Contains(raw, "LOCATION:闵行 上院111") || !strings.Contains(raw, "数据结构") {
		t.Fatal(raw)
	}
	q.Semester = "2026-2027-1"
	page1 = strings.Replace(first, "2027-01-12(08:00-10:00)", "2027-01-12 (8:00~10:00)", 1)
	next, _, err := c.ExportExamCalendar(ctx, q)
	if err != nil || next.Path == out.Path {
		t.Fatal(next, err)
	}
	cal2, _ := readCalendarFile(t, next)
	if cal2.Events()[0].Id() != cal.Events()[0].Id() {
		t.Fatal("exam UID changed")
	}
	for _, bad := range []string{"2027-02-29(10:00-12:00)", "2027-01-12(12:00-10:00)", "2028-01-12(10:00-12:00)", "2027-01-12(10:00-25:00)", "时间另行通知", "09:00"} {
		page1 = strings.Replace(first, "2027-01-12(08:00-10:00)", bad, 1)
		if _, _, err := c.ExportExamCalendar(ctx, q); !core.IsFailureCode(err, core.ErrInvalidData) {
			t.Fatal(bad, err)
		}
	}
	page1 = first
	for _, bad := range []string{strings.Replace(last, "2026-2027", "2025-2026", 1), strings.Replace(last, `"xqmmc":"1"`, `"xqmmc":"2"`, 1), strings.Replace(last, `"xqmmc":"1"`, `"xqm":12`, 1), strings.Replace(last, "数据结构", "", 1)} {
		page2 = bad
		if _, _, err := c.ExportExamCalendar(ctx, q); !core.IsFailureCode(err, core.ErrInvalidData) {
			t.Fatal(bad, err)
		}
		if _, err := c.ExamSchedule(ctx, ExamScheduleQuery{Page: new(2), Semester: q.Semester}); !core.IsFailureCode(err, core.ErrInvalidData) {
			t.Fatal(bad, err)
		}
	}
	for _, bad := range []string{first, strings.Replace(last, "Result\":3", "Result\":4", 1), strings.Replace(last, "Page\":2", "Page\":1", 1), `{"totalPage":2,"totalResult":3,"items":[]}`} {
		page2 = bad
		if _, _, err := c.ExportExamCalendar(ctx, q); !core.IsFailureCode(err, core.ErrPagination) {
			t.Fatal(bad, err)
		}
	}
	page1 = `{"totalPage":1,"totalResult":1,"items":[{"kcmc":"未排项目","kssj":null}]}`
	if _, _, err := c.ExportExamCalendar(ctx, q); !core.IsFailureCode(err, core.ErrNotFound) {
		t.Fatal(err)
	}
	page1 = `{"totalPage":1,"totalResult":2,"items":[{"kcmc":"考试一","kssj":"2027-01-12(08:00-10:00)"},{"kcmc":"考试一","kssj":"2027-01-12 (8:00~10:00)"}]}`
	if _, _, err := c.ExportExamCalendar(ctx, q); !core.IsFailureCode(err, core.ErrInvalidData) {
		t.Fatal(err)
	}
	page1, page2, switched = first, last, true
	if _, _, err := c.ExportExamCalendar(ctx, q); !core.IsFailureCode(err, core.ErrChanged) {
		t.Fatal(err)
	}
	files, err := os.ReadDir(filepath.Dir(out.Path))
	if err != nil || len(files) != 2 {
		t.Fatal(files, err)
	}
}

func TestTimetableCalendarUsesOneAccountAndWritesPrivateEvents(t *testing.T) {
	store := &core.Store{HomeDir: t.TempDir(), Keyring: newFakeRing()}
	ctx := t.Context()
	login := func(key string) {
		t.Helper()
		jar := core.NewCookieJar([]core.CookieRecord{{Name: "sid", Value: key, Domain: "i.sjtu.edu.cn", Path: "/"}})
		if err := store.SaveTeachingSession(ctx, jar); err != nil {
			t.Fatal(err)
		}
	}
	login("calendar-secret")
	title := strings.Repeat("编译原理", 12) + ",a;b\\c\r\nATTENDEE:untrusted"
	row := map[string]any{"kcmc": title, "xm": "教师标记", "xqj": 5, "jc": "11-13节", "zcd": "1-4周(单),14-16周(双)", "cdmc": "东上院", "xqmc": "闵行"}
	switchAccount := false
	calls := 0
	c := &Client{Store: store, Now: func() time.Time { return time.Date(2026, 12, 31, 16, 3, 0, 0, time.UTC) }, HTTP: &http.Client{Transport: rtFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.URL.Host != "i.sjtu.edu.cn" || req.ParseForm() != nil || req.PostForm.Get("xnm") != "2026" || req.PostForm.Get("xqm") != "3" {
			t.Fatal(req.URL)
		}
		b, _ := json.Marshal(row)
		switch req.PostForm.Get("zs") {
		case "":
			return jsonResp(200, `{"kbList":[`+string(b)+","+string(b)+`],"sjkList":[{"kcmc":"不导出的实践课"}]}`), nil
		case "1":
			if switchAccount {
				login("next-session")
			}
			return jsonResp(200, `{"kbList":[],"zs":1,"rqazcList":[{"xqj":1,"rq":"2026-09-14"}]}`), nil
		case "16":
			return jsonResp(200, `{"kbList":[`+string(b)+`],"zs":16,"rqazcList":[{"xqj":5,"rq":"2027-01-01"}]}`), nil
		default:
			t.Fatal(req.PostForm.Get("zs"))
			return nil, nil
		}
	})}}
	for _, q := range []TimetableCalendarQuery{{Week: "all"}, {ConfirmSave: true}, {ConfirmSave: true, Week: 31}, {ConfirmSave: true, Week: "all", Semester: "bad"}} {
		if _, _, err := c.ExportTimetableCalendar(ctx, q); !core.IsFailureCode(err, core.ErrUsage) || calls != 0 {
			t.Fatal(q, calls, err)
		}
	}
	q := TimetableCalendarQuery{Week: "all", ConfirmSave: true}
	out, text, err := c.ExportTimetableCalendar(ctx, q)
	if err != nil || out.Events != 4 || calls != 2 || !strings.Contains(text, "1 条实践课") || strings.Contains(text, "东上院") {
		t.Fatal(out, text, err)
	}
	cal, raw := readCalendarFile(t, out)
	if summary := cal.Events()[0].GetProperty(ics.ComponentPropertySummary); summary == nil || summary.Value != CleanField(title) {
		t.Fatalf("event title did not round-trip: %+v", summary)
	}
	if strings.Contains(raw, "教师标记") || strings.Contains(raw, "calendar-secret") || strings.Contains(raw, "\nATTENDEE:") || strings.Contains(raw, "不导出的实践课") ||
		strings.Count(raw, "CLASS:PRIVATE") != 4 || !strings.Contains(raw, "LOCATION:闵行 东上院") || !strings.Contains(raw, "DTSTART:20270101T100000Z") || !strings.Contains(raw, "DTEND:20270101T122000Z") {
		t.Fatal(raw)
	}
	week, _, err := c.ExportTimetableCalendar(ctx, TimetableCalendarQuery{Week: 16, ConfirmSave: true})
	if err != nil || week.Events != 1 || week.Path == out.Path {
		t.Fatal(week, err)
	}
	weekly, _ := readCalendarFile(t, week)
	if weekly.Events()[0].Id() != cal.Events()[3].Id() {
		t.Fatal("event UID changed")
	}
	row["zcd"] = "待定"
	if _, _, err := c.ExportTimetableCalendar(ctx, q); !core.IsFailureCode(err, core.ErrInvalidData) {
		t.Fatal(err)
	}
	row["zcd"] = "1-8周"
	switchAccount = true
	if _, _, err := c.ExportTimetableCalendar(ctx, q); !core.IsFailureCode(err, core.ErrChanged) {
		t.Fatal(err)
	}
	files, err := os.ReadDir(filepath.Dir(out.Path))
	if err != nil || len(files) != 2 {
		t.Fatal(files, err)
	}
}

func TestTimetableCalendarRejectsMixedWeeks(t *testing.T) {
	c := &Client{Store: &core.Store{HomeDir: t.TempDir(), Keyring: newFakeRing()}, Now: func() time.Time { return time.Date(2027, 1, 1, 9, 0, 0, 0, shanghaiLoc) }}
	if err := c.Store.SaveTeachingSession(t.Context(), core.NewCookieJar([]core.CookieRecord{{Name: "sid", Value: "fake", Domain: "i.sjtu.edu.cn", Path: "/"}})); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{`{"xqj":2,"rq":"2027-01-05"}`, `{"xqj":5,"rq":"2027-01-08"}`, `{"xqj":2,"rq":"2026-12-30"}`} {
		c.HTTP = &http.Client{Transport: rtFunc(func(req *http.Request) (*http.Response, error) {
			if req.PostFormValue("zs") == "1" {
				return jsonResp(200, `{"kbList":[],"zs":1,"rqazcList":[{"xqj":1,"rq":"2026-09-14"}]}`), nil
			}
			return jsonResp(200, `{"kbList":[{"kcmc":"a","xqj":2,"jc":"1-2节"}],"zs":16,"rqazcList":[{"xqj":5,"rq":"2027-01-01"},`+bad+`]}`), nil
		})}
		if _, _, err := c.ExportTimetableCalendar(t.Context(), TimetableCalendarQuery{Week: "current", ConfirmSave: true}); !core.IsFailureCode(err, core.ErrWrongDate) {
			t.Fatal(bad, err)
		}
	}
	if _, err := os.Stat(filepath.Join(c.Store.HomeDir, "downloads")); !os.IsNotExist(err) {
		t.Fatalf("unexpected download directory after rejected dates: %v", err)
	}
}

func TestSaveDownloadCannotOverwriteOrEscape(t *testing.T) {
	c := &Client{Store: &core.Store{HomeDir: t.TempDir()}}
	path, err := c.saveDownload(t.Context(), "one.ics", []byte("first"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"one.ics", "../other.ics", `..\other.ics`, "x:y"} {
		if _, err := c.saveDownload(t.Context(), name, []byte("second")); !core.IsFailureCode(err, core.ErrDownload) {
			t.Fatal(name, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.saveDownload(ctx, "cancel.ics", []byte("other")); !core.IsFailureCode(err, core.ErrInterrupted) {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "first" {
		t.Fatal(string(data), err)
	}
}
