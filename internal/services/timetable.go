package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

var (
	isoDatePattern  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	firstIntPattern = regexp.MustCompile(`\d+`)
)

// ShanghaiDay formats t as YYYY-MM-DD in Asia/Shanghai.
func ShanghaiDay(t time.Time) string {
	return t.In(shanghaiLoc).Format("2006-01-02")
}

// CurrentSemester infers the SJTU academic term (YYYY-YYYY-{1,2,3}) for t in Shanghai time.
func CurrentSemester(t time.Time) string {
	if p := academicPeriodOn(ShanghaiDay(t)); p.semester != "" {
		return p.semester
	}
	// During breaks and outside the published terms, keep the monthly default.
	local := t.In(shanghaiLoc)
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

// The saved teaching role selects the personal timetable. Only students can opt into graduate schedules.
type TimetableQuery struct {
	Graduate bool   `json:"graduate,omitempty" jsonschema:"默认按登录身份查询，教师查本人授课安排。学生可传 true 指定研究生平台。"`
	Semester string `json:"semester,omitempty" jsonschema:"例如 2026-2027-1，末位 1 秋、2 春、3 夏。默认按内置校历的学期，假期及未收录日期按上海月份推算。"`
	Week     any    `json:"week,omitempty" jsonschema:"教学周为 1 到 30、current（本周）或 next（下周）。留空查询全学期。"`
	Weekday  int    `json:"weekday,omitempty" jsonschema:"只看指定星期的课程。1 是周一，7 是周日。"`
	Date     string `json:"date,omitempty" jsonschema:"上海日期 YYYY-MM-DD、today 或 tomorrow。不能同时给 week 或 weekday。"`
}

// TimetableItem is one scheduled class entry.
type TimetableItem struct {
	CourseName string `json:"courseName"`
	CourseCode string `json:"courseCode,omitempty"`
	ClassName  string `json:"className,omitempty"`
	Teacher    string `json:"teacher,omitempty"`
	Credits    string `json:"credits,omitempty"`
	Weekday    int    `json:"weekday"`
	Date       string `json:"date,omitempty"`
	Periods    string `json:"periods,omitempty"`
	StartTime  string `json:"startTime,omitempty"`
	EndTime    string `json:"endTime,omitempty"`
	Weeks      string `json:"weeks,omitempty"`
	Campus     string `json:"campus,omitempty"`
	Classroom  string `json:"classroom,omitempty"`
}

// PracticeCourse is an unscheduled / practical course entry.
type PracticeCourse struct {
	CourseName string `json:"courseName"`
	Teacher    string `json:"teacher,omitempty"`
	Time       string `json:"time,omitempty"`
	Location   string `json:"location,omitempty"`
	Weeks      string `json:"weeks,omitempty"`
	Credits    string `json:"credits,omitempty"`
}

// Keep school-wide directions separate from the actual portal rows.
type TimetableAdjustment struct {
	Note             string          `json:"note"`
	URL              string          `json:"url"`
	ReferenceDate    string          `json:"referenceDate,omitempty"`
	ReferenceWeek    int             `json:"referenceWeek,omitempty"`
	ReferenceWeekday int             `json:"referenceWeekday,omitempty"`
	Items            []TimetableItem `json:"items"`
}

// Timetable is the structured output of get_sjtu_timetable.
type Timetable struct {
	Teacher     bool                 `json:"teacher,omitempty"`
	Graduate    bool                 `json:"graduate,omitempty"`
	Semester    string               `json:"semester"`
	Date        string               `json:"date,omitempty"`
	Week        int                  `json:"week,omitempty"`
	Weekday     int                  `json:"weekday,omitempty"`
	FetchedAt   string               `json:"fetchedAt"`
	Items       []TimetableItem      `json:"items"`
	Practice    []PracticeCourse     `json:"practice"`
	Adjustment  *TimetableAdjustment `json:"adjustment,omitempty"`
	firstMonday time.Time
}

type validatedTimetableQuery struct {
	semester string
	weekNum  int
	weekRel  string // "current" or "next"
	weekday  int
	date     string
}

func validateTimetableQuery(q TimetableQuery) (validatedTimetableQuery, error) {
	var out validatedTimetableQuery
	if q.Semester != "" {
		if _, err := semesterForm(q.Semester); err != nil {
			return out, err
		}
		out.semester = q.Semester
	}
	if q.Week != nil && q.Week != "" {
		switch v := q.Week.(type) {
		case int:
			if v < 1 || v > 30 {
				return out, core.NewFailure(core.ErrUsage)
			}
			out.weekNum = v
		case float64:
			n := int(v)
			if float64(n) != v || n < 1 || n > 30 {
				return out, core.NewFailure(core.ErrUsage)
			}
			out.weekNum = n
		case string:
			if v == "current" || v == "next" {
				out.weekRel = v
			} else {
				return out, core.NewFailure(core.ErrUsage)
			}
		default:
			return out, core.NewFailure(core.ErrUsage)
		}
	}
	if q.Weekday != 0 {
		if q.Weekday < 1 || q.Weekday > 7 {
			return out, core.NewFailure(core.ErrUsage)
		}
		out.weekday = q.Weekday
	}
	if q.Date != "" {
		if q.Date != "today" && q.Date != "tomorrow" {
			if !isoDatePattern.MatchString(q.Date) {
				return out, core.NewFailure(core.ErrUsage)
			}
			if _, err := time.Parse("2006-01-02", q.Date); err != nil {
				return out, core.NewFailure(core.ErrUsage)
			}
		}
		out.date = q.Date
	}
	if out.date != "" && (out.weekNum != 0 || out.weekRel != "" || out.weekday != 0) {
		return out, core.NewFailure(core.ErrUsage)
	}
	return out, nil
}

type flexInt struct {
	set bool
	val int
}

func (f *flexInt) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "" || s == "null" {
		return nil
	}
	if strings.HasPrefix(s, `"`) {
		var str string
		if err := json.Unmarshal(b, &str); err != nil {
			return err
		}
		n, err := strconv.Atoi(strings.TrimSpace(str))
		if err != nil {
			return err
		}
		f.set, f.val = true, n
		return nil
	}
	var n int
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	f.set, f.val = true, n
	return nil
}

type rawKBItem struct {
	KCMC  string  `json:"kcmc"`
	KCH   string  `json:"kch"`
	JXBMC string  `json:"jxbmc"`
	XM    string  `json:"xm"`
	XF    string  `json:"xf"`
	XQJ   flexInt `json:"xqj"`
	JC    string  `json:"jc"`
	JCS   string  `json:"jcs"`
	ZCD   string  `json:"zcd"`
	XQMC  string  `json:"xqmc"`
	CDMC  string  `json:"cdmc"`
}

type rawPracticeItem struct {
	KCMC  string `json:"kcmc"`
	JSXM  string `json:"jsxm"`
	SKSJ  string `json:"sksj"`
	JXDD  string `json:"jxdd"`
	QSJSZ string `json:"qsjsz"`
	XF    string `json:"xf"`
}

type rawCalendarDay struct {
	XQJ flexInt `json:"xqj"`
	RQ  string  `json:"rq"`
}

type rawTimetableResp struct {
	KBList    []rawKBItem       `json:"kbList"`
	SJKList   []rawPracticeItem `json:"sjkList"`
	ZS        flexInt           `json:"zs"`
	RQAZCList []rawCalendarDay  `json:"rqazcList"`
}

func fetchRawSchedule(ctx context.Context, httpClient *http.Client, jar *core.CookieJar, semester string, week int) (*rawTimetableResp, error) {
	if jar.Role == core.RoleTeacher {
		return nil, studentOnlyError()
	}
	form, err := semesterForm(semester)
	if err != nil {
		return nil, err
	}

	var raw json.RawMessage
	if week == 0 {
		form.Set("kzlx", "ck")
		form.Set("xsdm", "")
		raw, err = core.TeachingPost(
			ctx, httpClient, jar,
			"/kbcx/xskbcx_cxXsgrkb.html?gnmkdm=N2151",
			"/kbcx/xskbcx_cxXsgrkbIndex.html?gnmkdm=N2151",
			form,
		)
	} else {
		form.Set("zs", strconv.Itoa(week))
		form.Set("kblx", "1")
		form.Set("doType", "app")
		form.Set("xh", "")
		raw, err = core.TeachingPost(
			ctx, httpClient, jar,
			"/kbcx/xskbcxMobile_cxXsKb.html?gnmkdm=N2154",
			"/kbcx/xskbcxZccx_cxXskbcxIndex.html?gnmkdm=N2154",
			form,
		)
	}
	if err != nil {
		return nil, err
	}
	// Verify kbList is explicitly present as a JSON array (null or missing must fail).
	var probe struct {
		KBList json.RawMessage `json:"kbList"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil || len(probe.KBList) == 0 || probe.KBList[0] != '[' {
		return nil, core.NewFailure(core.ErrInvalidData)
	}
	var parsed rawTimetableResp
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, core.NewFailure(core.ErrInvalidData)
	}
	for _, row := range parsed.KBList {
		if CleanField(row.KCMC) == "" || !row.XQJ.set || row.XQJ.val < 1 || row.XQJ.val > 7 {
			return nil, core.NewFailure(core.ErrInvalidData)
		}
	}
	for _, row := range parsed.SJKList {
		if CleanField(row.KCMC) == "" {
			return nil, core.NewFailure(core.ErrInvalidData)
		}
	}
	if week != 0 && (!parsed.ZS.set || parsed.ZS.val != week) {
		return nil, core.NewFailure(core.ErrWrongWeek)
	}
	if week != 0 {
		// A valid anchor day alone is insufficient. Every returned date
		// must agree with its weekday and belong to that same calendar week.
		var monday time.Time
		for _, day := range parsed.RQAZCList {
			if !day.XQJ.set {
				continue
			}
			date, err := time.Parse(time.DateOnly, CleanField(day.RQ))
			wd := day.XQJ.val
			if err != nil || wd < 1 || wd > 7 || int(date.Weekday()) != wd%7 {
				return nil, core.NewFailure(core.ErrWrongDate)
			}
			anchor := date.AddDate(0, 0, 1-wd)
			if !monday.IsZero() && !anchor.Equal(monday) {
				return nil, core.NewFailure(core.ErrWrongDate)
			}
			monday = anchor
		}
	}
	return &parsed, nil
}

func teachingMonday(days []rawCalendarDay) (time.Time, error) {
	for _, day := range days {
		if day.XQJ.set && day.XQJ.val == 1 {
			return time.Parse(time.DateOnly, CleanField(day.RQ))
		}
	}
	return time.Time{}, core.NewFailure(core.ErrWrongDate)
}

// FetchTimetableWithJar queries the selected timetable using an explicit CookieJar.
func FetchTimetableWithJar(ctx context.Context, httpClient *http.Client, jar *core.CookieJar, q TimetableQuery, now time.Time) (*Timetable, error) {
	if jar.Role == core.RoleTeacher && q.Graduate {
		return nil, teachingError(core.ErrDenied, "研究生个人课表仅支持学生身份。教师请去掉 graduate 或 --graduate 查询本人授课课表。")
	}
	v, err := validateTimetableQuery(q)
	if err != nil {
		return nil, err
	}
	date := v.date
	if date == "today" {
		date = ShanghaiDay(now)
	} else if date == "tomorrow" {
		date = ShanghaiDay(now.Add(24 * time.Hour))
	}
	anchor := date
	if v.weekRel == "current" {
		anchor = ShanghaiDay(now)
	} else if v.weekRel == "next" {
		anchor = ShanghaiDay(now.Add(7 * 24 * time.Hour))
	}

	semester := v.semester
	if semester == "" {
		ref := now
		if anchor != "" {
			if parsedAnchor, err := time.ParseInLocation("2006-01-02", anchor, shanghaiLoc); err == nil {
				ref = parsedAnchor
			}
		}
		semester = CurrentSemester(ref)
		if _, err := semesterForm(semester); err != nil {
			return nil, err
		}
		// A relative week may span a break and a term, e.g. the spring
		// semester starting Wednesday 2027-02-17. Keep the original anchor
		// for the teaching site's date check.
		if v.weekRel != "" && academicPeriodOn(anchor).semester == "" {
			monday := ref.AddDate(0, 0, -(int(ref.Weekday())+6)%7)
			for i := range 7 {
				if p := academicPeriodOn(ShanghaiDay(monday.AddDate(0, 0, i))); p.semester != "" {
					semester = p.semester
					break
				}
			}
		}
	}

	week := v.weekNum
	weekday := v.weekday
	graduate := jar.Role == core.RoleGraduate || q.Graduate
	if jar.Role == core.RoleTeacher || graduate {
		session := teachingSession{ctx, httpClient, jar}
		tt := Timetable{
			Teacher: jar.Role == core.RoleTeacher, Graduate: graduate,
			Semester: semester, Date: date, Week: week, Weekday: weekday,
			FetchedAt: now.UTC().Format(time.RFC3339), Items: []TimetableItem{}, Practice: []PracticeCourse{},
		}
		if tt.Teacher {
			return teacherTimetable(session, tt, anchor)
		}
		return graduateTimetable(session, tt, anchor)
	}
	firstWeek := week
	if anchor != "" {
		firstWeek = 1
	}
	data, err := fetchRawSchedule(ctx, httpClient, jar, semester, firstWeek)
	if err != nil {
		return nil, err
	}
	if anchor != "" {
		mondayTime, mErr := teachingMonday(data.RQAZCList)
		anchorTime, aErr := time.Parse("2006-01-02", anchor)
		if mErr != nil || aErr != nil {
			return nil, core.NewFailure(core.ErrWrongDate)
		}
		diffDays := int(anchorTime.Sub(mondayTime).Hours() / 24)
		if anchorTime.Before(mondayTime) {
			return nil, core.NewFailure(core.ErrWrongDate)
		}
		week = diffDays/7 + 1
		if week < 1 || week > 30 {
			return nil, core.NewFailure(core.ErrWrongDate)
		}
		if week != 1 {
			data, err = fetchRawSchedule(ctx, httpClient, jar, semester, week)
			if err != nil {
				return nil, err
			}
		}
		anchorWD := int(anchorTime.Weekday())
		if anchorWD == 0 {
			anchorWD = 7
		}
		confirmed := false
		for _, day := range data.RQAZCList {
			if CleanField(day.RQ) == anchor && day.XQJ.set && day.XQJ.val == anchorWD {
				confirmed = true
				break
			}
		}
		if !confirmed {
			return nil, core.NewFailure(core.ErrWrongDate)
		}
		if date != "" {
			weekday = anchorWD
		}
	}

	dateByDay := map[int]string{}
	if week != 0 {
		for _, day := range data.RQAZCList {
			if day.XQJ.set {
				dateByDay[day.XQJ.val] = CleanField(day.RQ)
			}
		}
	}

	items := make([]TimetableItem, 0, len(data.KBList))
	for _, row := range data.KBList {
		if weekday != 0 && row.XQJ.val != weekday {
			continue
		}
		periods := CleanField(row.JC)
		if periods == "" {
			periods = CleanField(row.JCS)
		}
		block, _ := parsePeriods(periods)
		items = append(items, TimetableItem{
			CourseName: CleanField(row.KCMC),
			CourseCode: CleanField(row.KCH),
			ClassName:  CleanField(row.JXBMC),
			Teacher:    CleanField(row.XM),
			Credits:    CleanField(row.XF),
			Weekday:    row.XQJ.val,
			Date:       dateByDay[row.XQJ.val],
			Periods:    periods,
			StartTime:  block.Start,
			EndTime:    block.End,
			Weeks:      CleanField(row.ZCD),
			Campus:     CleanField(row.XQMC),
			Classroom:  CleanField(row.CDMC),
		})
	}
	sortTimetableItems(items)

	practice := make([]PracticeCourse, 0)
	if weekday == 0 {
		for _, row := range data.SJKList {
			practice = append(practice, PracticeCourse{
				CourseName: CleanField(row.KCMC),
				Teacher:    CleanField(row.JSXM),
				Time:       CleanField(row.SKSJ),
				Location:   CleanField(row.JXDD),
				Weeks:      CleanField(row.QSJSZ),
				Credits:    CleanField(row.XF),
			})
		}
	}
	return &Timetable{
		Semester:  semester,
		Date:      date,
		Week:      week,
		Weekday:   weekday,
		FetchedAt: now.UTC().Format(time.RFC3339),
		Items:     items,
		Practice:  practice,
	}, nil
}

func sortTimetableItems(items []TimetableItem) {
	periodOrder := func(s string) int {
		n, err := strconv.Atoi(firstIntPattern.FindString(s))
		if err != nil {
			return 99
		}
		return n
	}
	slices.SortStableFunc(items, func(a, b TimetableItem) int {
		if a.Weekday != b.Weekday {
			return a.Weekday - b.Weekday
		}
		return periodOrder(a.Periods) - periodOrder(b.Periods)
	})
}

// FetchTimetable queries the selected timetable using the encrypted local teaching session.
func (c *Client) FetchTimetable(ctx context.Context, q TimetableQuery) (*Timetable, error) {
	if _, err := validateTimetableQuery(q); err != nil {
		return nil, err
	}
	return core.WithTeachingSession(ctx, c.Store, func(jar *core.CookieJar) (*Timetable, error) {
		now := c.now()
		tt, err := FetchTimetableWithJar(ctx, c.httpClient(), jar, q, now)
		if err != nil || tt.Date == "" || academicPeriodOn(tt.Date).semester == "" {
			return tt, err
		}
		day, _, err := c.TeachingWeek(TeachingWeekQuery{Date: &tt.Date})
		if err != nil {
			return nil, err
		}
		if day.NoticeURL == "" {
			return tt, nil
		}
		if day.Semester != tt.Semester || day.Week != tt.Week || day.Weekday != tt.Weekday {
			return nil, core.NewFailure(core.ErrWrongDate)
		}
		a := &TimetableAdjustment{URL: day.NoticeURL, Items: []TimetableItem{}}
		tt.Adjustment = a
		caveat := "医学院及特殊教学安排请核对院系通知。"
		if tt.Graduate {
			caveat = "这是校级安排，非全日制等研究生请核对研究生院和院系通知。"
		}
		if day.Holiday != "" {
			a.Note = day.Holiday + "放假。保留当天原记录，请勿仅凭常规排课判断是否上课。" + caveat
			return tt, nil
		}
		// A makeup day can reference another week, including a day which is
		// itself a holiday. Request that original date without shifting it again.
		base, err := time.Parse(time.DateOnly, tt.Date)
		if err != nil || day.MakeupWeek < 1 || day.MakeupWeekday < 1 {
			return nil, core.NewFailure(core.ErrWrongDate)
		}
		offset := (day.MakeupWeek-day.Week)*7 + day.MakeupWeekday - day.Weekday
		refDate := base.AddDate(0, 0, offset).Format(time.DateOnly)
		ref, err := FetchTimetableWithJar(ctx, c.httpClient(), jar, TimetableQuery{Graduate: tt.Graduate, Date: refDate, Semester: tt.Semester}, now)
		if err != nil {
			return nil, err
		}
		if ref.Week != day.MakeupWeek || ref.Weekday != day.MakeupWeekday {
			return nil, core.NewFailure(core.ErrWrongDate)
		}
		a.ReferenceDate, a.ReferenceWeek, a.ReferenceWeekday, a.Items = refDate, ref.Week, ref.Weekday, ref.Items
		a.Note = fmt.Sprintf("学校通知按第 %d 周%s课表执行。参考日为 %s，当天原记录另列。", ref.Week, dayLabel(ref.Weekday), refDate) + caveat
		if len(a.Items) == 0 {
			a.Note += "未返回参考日课程，请向院系确认。"
		}
		return tt, nil
	})
}

func dayLabel(day int) string {
	days := []rune("一二三四五六日")
	if day < 1 || day > 7 {
		return ""
	}
	return "周" + string(days[day-1])
}

func (tt *Timetable) title() string {
	if tt.Teacher {
		return "教师授课课表"
	}
	if tt.Graduate {
		return "研究生课表"
	}
	return "本科课表"
}

// FormatTimetable formats a Timetable for human reading in CLI and MCP responses.
func FormatTimetable(data *Timetable) string {
	var header []string
	header = append(header, data.Semester)
	if data.Week != 0 {
		header = append(header, fmt.Sprintf("第 %d 周", data.Week))
	} else {
		header = append(header, "全学期")
	}
	if data.Date != "" {
		header = append(header, data.Date)
	} else if data.Weekday != 0 && len(data.Items) > 0 && data.Items[0].Date != "" {
		header = append(header, data.Items[0].Date)
	}
	if data.Weekday != 0 {
		header = append(header, dayLabel(data.Weekday))
	}
	header = append(header, fmt.Sprintf("%s · %d 条", data.title(), len(data.Items)))

	lines := []string{strings.Join(header, "  ")}
	if a := data.Adjustment; a != nil {
		lines = append(lines, "学校通知  "+a.Note, a.URL)
		if a.ReferenceDate != "" {
			ref := &Timetable{Teacher: data.Teacher, Graduate: data.Graduate, Semester: data.Semester, Date: a.ReferenceDate, Week: a.ReferenceWeek, Weekday: a.ReferenceWeekday, Items: a.Items}
			lines = append(lines, "调课参考（原课表日期）", FormatTimetable(ref))
		}
		lines = append(lines, "当天原记录  "+data.Date)
	}
	lastDay := 0
	for _, item := range data.Items {
		if data.Weekday == 0 && item.Weekday != lastDay {
			lastDay = item.Weekday
			parts := []string{dayLabel(lastDay)}
			if item.Date != "" {
				parts = append(parts, item.Date)
			}
			lines = append(lines, "", strings.Join(parts, "  "))
		}
		periods := item.Periods
		if periods == "" {
			periods = "节次待定"
		} else if item.StartTime != "" {
			periods += "  " + item.StartTime + "–" + item.EndTime
		}
		row := []string{periods, item.CourseName}
		if item.Classroom != "" {
			row = append(row, item.Classroom)
		}
		lines = append(lines, "  "+strings.Join(row, "  "))
		var detail []string
		if data.Teacher && item.ClassName != "" {
			detail = append(detail, item.ClassName)
		}
		for _, v := range []string{item.Campus, item.Teacher, item.Weeks, item.CourseCode} {
			if v != "" {
				detail = append(detail, v)
			}
		}
		if len(detail) > 0 {
			lines = append(lines, "    "+strings.Join(detail, " · "))
		}
	}
	if len(data.Items) == 0 {
		lines = append(lines, "本次未返回匹配的排课记录。请核对学期和筛选条件。")
	}
	if len(data.Practice) > 0 {
		lines = append(lines, "", "实践教学")
		for _, p := range data.Practice {
			var parts []string
			for _, v := range []string{p.CourseName, p.Time, p.Weeks, p.Location, p.Teacher} {
				if v != "" {
					parts = append(parts, v)
				}
			}
			lines = append(lines, "  "+strings.Join(parts, "  "))
		}
	}
	if data.Weekday != 0 {
		lines = append(lines, "按星期筛选时仅列出有固定星期的课程。")
	}
	return strings.Join(lines, "\n")
}
