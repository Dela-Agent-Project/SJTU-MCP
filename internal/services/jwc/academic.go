package jwc

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

// The labels and inclusive dates follow the two published calendars. In 2027
// the spring term starts on Wednesday. The exam dates continue past week 18.
const (
	academicNote   = "按学校公布的校历及调课通知。个人课程与考试另查，医学院、非全日制专业学位研究生和终身教育学院等以另行通知为准。"
	calendar2025   = "https://jwc.sjtu.edu.cn/info/1252/127311.htm"
	calendar2026   = "https://jwc.sjtu.edu.cn/info/1252/127301.htm"
	break2025      = "https://www.sjtu.edu.cn/tg/20250325/208440.html"
	break2026      = "https://www.sjtu.edu.cn/tg/20251126/217243.html"
	break2027      = "https://www.sjtu.edu.cn/tg/20261210/228451.html"
	anniversary130 = "https://zias.sjtu.edu.cn/info/1015/19078.htm"
)

type Period struct {
	Start, End            string
	year, label, Semester string
	examsFrom, source     string
}

var academicPeriods = []Period{
	{"2025-09-15", "2026-01-18", "2025-2026", "秋季学期", "2025-2026-1", "2026-01-05", calendar2025},
	{"2026-01-19", "2026-03-01", "2025-2026", "寒假", "", "", calendar2025},
	{"2026-03-02", "2026-07-05", "2025-2026", "春季学期", "2025-2026-2", "2026-06-22", calendar2025},
	{"2026-07-06", "2026-08-02", "2025-2026", "夏季学期", "2025-2026-3", "", calendar2025},
	{"2026-08-03", "2026-09-13", "2025-2026", "暑假", "", "", calendar2025},
	{"2026-09-14", "2027-01-17", "2026-2027", "秋季学期", "2026-2027-1", "2027-01-04", calendar2026},
	{"2027-01-18", "2027-02-16", "2026-2027", "寒假", "", "", calendar2026},
	{"2027-02-17", "2027-06-22", "2026-2027", "春季学期", "2026-2027-2", "2027-06-10", calendar2026},
	{"2027-06-23", "2027-07-20", "2026-2027", "暑假（通识、公共选修等暑期课程）", "", "", calendar2026},
	{"2027-07-21", "2027-09-05", "2026-2027", "暑假（暑期课程及社会实践）", "", "", calendar2026},
}

var academicHolidays = []struct{ from, to, name, url string }{
	{"2025-10-01", "2025-10-08", "国庆、中秋", break2025},
	{"2026-01-01", "2026-01-03", "元旦", break2026},
	{"2026-04-04", "2026-04-06", "清明节", break2026},
	{"2026-04-07", "2026-04-08", "建校130周年校庆", anniversary130},
	{"2026-05-01", "2026-05-05", "劳动节", break2026},
	{"2026-06-19", "2026-06-21", "端午节", break2026},
	{"2026-09-25", "2026-09-27", "中秋节", break2026},
	{"2026-10-01", "2026-10-07", "国庆节", break2026},
	{"2027-01-01", "2027-01-03", "元旦", break2027},
	{"2027-04-03", "2027-04-05", "清明节", break2027},
	{"2027-05-01", "2027-05-05", "劳动节", break2027},
	{"2027-06-09", "2027-06-09", "端午节", break2027},
}

var academicMakeups = []struct {
	date          string
	week, weekday int
	url           string
}{
	{"2025-09-28", 4, 2, break2025},
	{"2025-10-11", 4, 3, break2025},
	{"2026-01-04", 16, 5, break2026},
	{"2026-04-11", 6, 2, anniversary130},
	{"2026-05-09", 10, 1, break2026},
	{"2026-09-20", 3, 5, break2026},
	{"2026-10-10", 4, 2, break2026},
	{"2027-05-08", 12, 1, break2027},
}

func PeriodOn(date string) Period {
	for _, p := range academicPeriods {
		if date >= p.Start && date <= p.End {
			return p
		}
	}
	return Period{}
}

// Term dates are local calendar days, represented at midnight UTC like the portal's dates.
func (p Period) FirstMonday() time.Time {
	first, err := time.Parse(time.DateOnly, p.Start)
	if err != nil || p.Semester == "" {
		return time.Time{}
	}
	return first.AddDate(0, 0, -(int(first.Weekday())+6)%7)
}

// The published spring exam period can extend past the last numbered week.
func (p Period) WeekOn(day time.Time) int {
	monday := p.FirstMonday()
	if monday.IsZero() || day.Before(monday) || day.Format(time.DateOnly) > p.End {
		return 0
	}
	week := int(day.Sub(monday)/(7*24*time.Hour)) + 1
	if week > 18 {
		return 0
	}
	return week
}

type TeachingWeekQuery struct {
	Date *string `json:"date,omitempty" jsonschema:"上海日期 YYYY-MM-DD、today 或 tomorrow。默认今天，覆盖 2025-09-15 至 2027-09-05。"`
}

type TeachingWeek struct {
	Date          string `json:"date"`
	Weekday       int    `json:"weekday"`
	AcademicYear  string `json:"academicYear"`
	Period        string `json:"period"`
	PeriodStart   string `json:"periodStart"`
	PeriodEnd     string `json:"periodEnd"`
	Semester      string `json:"semester,omitempty"`
	Week          int    `json:"week,omitempty"`
	ExamPeriod    bool   `json:"examPeriod"`
	Holiday       string `json:"holiday,omitempty"`
	MakeupWeek    int    `json:"makeupWeek,omitempty"`
	MakeupWeekday int    `json:"makeupWeekday,omitempty"`
	CalendarURL   string `json:"calendarUrl"`
	NoticeURL     string `json:"noticeUrl,omitempty"`
	Note          string `json:"note"`
}

// TeachingWeek uses public school dates only. It never shifts a student's own timetable.
func (c *Client) TeachingWeek(q TeachingWeekQuery) (*TeachingWeek, string, error) {
	date := "today"
	if q.Date != nil {
		date = *q.Date
	}
	switch date {
	case "today":
		date = shared.ShanghaiDay(c.Time())
	case "tomorrow":
		date = shared.ShanghaiDay(c.Time().In(shared.Shanghai).AddDate(0, 0, 1))
	}
	day, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	p := PeriodOn(date)
	if p.year == "" {
		return nil, "", shared.Failure(core.ErrNotFound, "内置校历覆盖 2025-09-15 至 2027-09-05。其他日期请用 list_jwc_notices 选择 calendar 栏目，或运行 sjtu-mcp jwc list --category calendar。")
	}
	out := &TeachingWeek{
		Date: date, Weekday: (int(day.Weekday())+6)%7 + 1,
		AcademicYear: p.year, Period: p.label, PeriodStart: p.Start, PeriodEnd: p.End, Semester: p.Semester,
		ExamPeriod:  p.examsFrom != "" && date >= p.examsFrom,
		CalendarURL: p.source,
		Note:        academicNote,
	}
	if p.Semester != "" {
		out.Week = p.WeekOn(day)
		if out.Week == 0 {
			out.Note = "校历将这一天列入春季考试期，未标出对应的春季周次。" + out.Note
		}
	}
	for _, h := range academicHolidays {
		if date >= h.from && date <= h.to {
			out.Holiday, out.NoticeURL = h.name, h.url
			break
		}
	}
	for _, m := range academicMakeups {
		if m.date == date {
			out.MakeupWeek, out.MakeupWeekday, out.NoticeURL = m.week, m.weekday, m.url
			break
		}
	}
	header := fmt.Sprintf("%s %s  %s 学年%s", date, shared.DayLabel(out.Weekday), p.year, p.label)
	if out.Week != 0 {
		header += fmt.Sprintf("第 %d 周", out.Week)
	}
	if out.ExamPeriod {
		header += "（考试周）"
	}
	lines := []string{header, p.label + "  " + p.Start + " 至 " + p.End}
	if out.Holiday != "" {
		lines = append(lines, out.Holiday+"放假")
	}
	if out.MakeupWeek > 0 {
		lines = append(lines, fmt.Sprintf("调课，按第 %d 周%s课表执行。", out.MakeupWeek, shared.DayLabel(out.MakeupWeekday)))
	}
	lines = append(lines, out.Note, out.CalendarURL)
	if out.NoticeURL != "" {
		lines = append(lines, out.NoticeURL)
	}
	return out, strings.Join(lines, "\n"), nil
}

type AcademicCalendarQuery struct {
	Year *string `json:"year,omitempty" jsonschema:"学年，2025-2026 或 2026-2027。默认按上海今天所在的学年。"`
}

type AcademicEvent struct {
	Kind          string `json:"kind"`
	Name          string `json:"name"`
	Start         string `json:"start"`
	End           string `json:"end"`
	MakeupWeek    int    `json:"makeupWeek,omitempty"`
	MakeupWeekday int    `json:"makeupWeekday,omitempty"`
	URL           string `json:"url"`
}

type AcademicCalendar struct {
	AcademicYear string          `json:"academicYear"`
	Items        []AcademicEvent `json:"items"`
	Note         string          `json:"note"`
}

func (c *Client) AcademicCalendar(q AcademicCalendarQuery) (*AcademicCalendar, string, error) {
	year := PeriodOn(shared.ShanghaiDay(c.Time())).year
	if q.Year != nil {
		year = *q.Year
		first, _, _ := strings.Cut(year, "-")
		n, err := strconv.Atoi(first)
		if err != nil || n < 1000 || n >= 9999 || year != fmt.Sprintf("%d-%d", n, n+1) {
			return nil, "", core.NewFailure(core.ErrUsage)
		}
	}
	out := &AcademicCalendar{AcademicYear: year, Note: academicNote}
	for _, p := range academicPeriods {
		if p.year != year {
			continue
		}
		kind := "学期"
		if p.Semester == "" {
			kind = "寒暑假"
		}
		out.Items = append(out.Items, AcademicEvent{Kind: kind, Name: p.label, Start: p.Start, End: p.End, URL: p.source})
		if p.examsFrom != "" {
			out.Items = append(out.Items, AcademicEvent{Kind: "考试期", Name: p.label + "考试期", Start: p.examsFrom, End: p.End, URL: p.source})
		}
	}
	if len(out.Items) == 0 {
		return nil, "", shared.Failure(core.ErrNotFound, "内置校历仅含 2025-2026 和 2026-2027 学年。其他学年请用 list_jwc_notices 选择 calendar 栏目，或运行 sjtu-mcp jwc list --category calendar。")
	}
	for _, h := range academicHolidays {
		if PeriodOn(h.from).year == year {
			out.Items = append(out.Items, AcademicEvent{Kind: "节假日", Name: h.name + "放假", Start: h.from, End: h.to, URL: h.url})
		}
	}
	for _, m := range academicMakeups {
		if PeriodOn(m.date).year == year {
			name := fmt.Sprintf("调课，按第 %d 周%s课表执行", m.week, shared.DayLabel(m.weekday))
			out.Items = append(out.Items, AcademicEvent{Kind: "调课", Name: name, Start: m.date, End: m.date, MakeupWeek: m.week, MakeupWeekday: m.weekday, URL: m.url})
		}
	}
	slices.SortStableFunc(out.Items, func(a, b AcademicEvent) int { return strings.Compare(a.Start, b.Start) })
	lines := []string{year + " 学年校历（含起止日）"}
	var sources []string
	for _, item := range out.Items {
		span := item.Start
		if item.End != item.Start {
			span += " 至 " + item.End
		}
		id := slices.Index(sources, item.URL)
		if id < 0 {
			id = len(sources)
			sources = append(sources, item.URL)
		}
		lines = append(lines, fmt.Sprintf("%s  %s [%d]", span, item.Name, id+1))
	}
	lines = append(lines, out.Note)
	for i, url := range sources {
		lines = append(lines, fmt.Sprintf("[%d] %s", i+1, url))
	}
	return out, strings.Join(lines, "\n"), nil
}

// CurrentSemester infers the SJTU academic term (YYYY-YYYY-{1,2,3}) for t in Shanghai time.
func CurrentSemester(t time.Time) string {
	if p := PeriodOn(shared.ShanghaiDay(t)); p.Semester != "" {
		return p.Semester
	}
	// During breaks and outside the published terms, keep the monthly default.
	local := t.In(shared.Shanghai)
	year, month := local.Year(), int(local.Month())
	start := year - 1
	if month >= 9 {
		start = year
	}
	term := 1
	switch {
	case month == 8:
		term = 3
	case month >= 3 && month <= 7:
		term = 2
	}
	return fmt.Sprintf("%d-%d-%d", start, start+1, term)
}

func PeriodForSemester(semester string) Period {
	for _, p := range academicPeriods {
		if p.Semester == semester {
			return p
		}
	}
	return Period{}
}
