package services

import (
	"cmp"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

// Don't assign dates to breaks, unnumbered exam days or unknown semesters.
func (tt *Timetable) teacherDate(week, weekday int) string {
	if tt.firstMonday.IsZero() {
		return ""
	}
	day := tt.firstMonday.AddDate(0, 0, (week-1)*7+weekday-1)
	date := day.Format(time.DateOnly)
	p := academicPeriodOn(date)
	if p.semester != tt.Semester || p.weekOn(day) != week {
		return ""
	}
	return date
}

func teacherName(row teachingRow) string {
	name := cmp.Or(row.text("jsxm"), row.text("xm"))
	return CleanField(staffNumber.ReplaceAllString(teacherPrefix.ReplaceAllString(name, ""), ""))
}

func teacherPractice(row teachingRow) PracticeCourse {
	name := row.text("kcmc")
	weeks := cmp.Or(row.text("qsjsz"), row.text("zcd"))
	// Some practical courses have only a formatted label. Retain just
	// the name and a recognizable week expression, never the trailing fields.
	if label, tail, ok := strings.Cut(row.text("qtkcgs"), "/"); ok {
		name = cmp.Or(name, label)
		part, _, _ := strings.Cut(tail, "/")
		if _, err := calendarWeeks(part); weeks == "" && err == nil {
			weeks = part
		}
	}
	return PracticeCourse{
		CourseName: CleanField(name), Teacher: teacherName(row),
		Time: CleanField(row.text("sksj")), Location: CleanField(row.text("jxdd")),
		Weeks: CleanField(weeks), Credits: CleanField(row.text("xf")),
	}
}

// The personal teacher page returns a whole term. Never request a student
// timetable to obtain dates or pass a caller-supplied staff identifier.
func teacherTimetable(s teachingSession, tt Timetable, anchor string) (*Timetable, error) {
	var term academicPeriod
	for _, p := range academicPeriods {
		if p.semester == tt.Semester {
			term = p
			break
		}
	}
	tt.firstMonday = term.firstMonday()
	if anchor != "" {
		day, err := time.Parse(time.DateOnly, anchor)
		tt.Week = term.weekOn(day)
		// A relative week can start during the break when classes begin midweek.
		if err != nil || tt.Week == 0 || tt.Date != "" && tt.Date < term.start {
			return nil, teachingError(core.ErrWrongDate, "校历无法确认这一天的授课周次，请核对学期或指定教学周查询。")
		}
		if tt.Date != "" {
			tt.Weekday = (int(day.Weekday())+6)%7 + 1
		}
	}

	form, err := semesterForm(tt.Semester)
	if err != nil {
		return nil, err
	}
	form.Set("kzlx", "ck")
	form.Set("djsktkb", "0")
	raw, err := core.TeachingPost(s.ctx, s.client, s.jar,
		"/kbcx/jskbcx_cxJsKb1.html?gnmkdm=N2150",
		"/kbcx/jskbcx_cxJskbcxIndex.html?gnmkdm=N2150", form)
	if err != nil {
		return nil, err
	}
	var data struct {
		Classes  []teachingRow `json:"kbList"`
		Practice []teachingRow `json:"sjkList"`
	}
	bad := teachingError(core.ErrInvalidData, "教师课表数据无法识别，请在教学信息服务网的「信息查询 → 个人课表查询」核对。")
	if json.Unmarshal(raw, &data) != nil || data.Classes == nil {
		return nil, bad
	}
	matchesTerm := func(row teachingRow) bool {
		return (!row.has("xnm") || row.text("xnm") == form.Get("xnm")) &&
			(!row.has("xqm") || row.text("xqm") == form.Get("xqm"))
	}
	for _, row := range data.Classes {
		wd, err := strconv.Atoi(row.text("xqj"))
		name := CleanField(row.text("kcmc"))
		if err != nil || wd < 1 || wd > 7 || name == "" || !matchesTerm(row) {
			return nil, bad
		}
		if tt.Weekday != 0 && tt.Weekday != wd {
			continue
		}
		periods := CleanField(cmp.Or(row.text("jc"), row.text("jcs")))
		block, _ := parsePeriods(periods)
		item := TimetableItem{
			CourseName: name, CourseCode: CleanField(row.text("kch")), ClassName: CleanField(row.text("jxbmc")),
			Teacher: teacherName(row), Credits: CleanField(row.text("xf")),
			Weekday: wd, Weeks: CleanField(row.text("zcd")), Periods: periods,
			StartTime: block.Start, EndTime: block.End,
			Campus: CleanField(row.text("xqmc")), Classroom: CleanField(row.text("cdmc")),
		}
		if tt.Week != 0 {
			weeks, err := calendarWeeks(item.Weeks)
			if err != nil {
				return nil, teachingError(core.ErrInvalidData, "教师课表中有无法确认的周次，请改查全学期课表核对。")
			}
			if !slices.Contains(weeks, tt.Week) {
				continue
			}
			item.Date = tt.teacherDate(tt.Week, wd)
		}
		tt.Items = append(tt.Items, item)
	}
	sortTimetableItems(tt.Items)
	if tt.Weekday == 0 {
		for _, row := range data.Practice {
			p := teacherPractice(row)
			if p.CourseName == "" || !matchesTerm(row) {
				return nil, bad
			}
			if tt.Week != 0 {
				weeks, err := calendarWeeks(p.Weeks)
				if err != nil {
					return nil, teachingError(core.ErrInvalidData, "实践课周次无法确认，请改查全学期教师课表核对。")
				}
				if !slices.Contains(weeks, tt.Week) {
					continue
				}
			}
			tt.Practice = append(tt.Practice, p)
		}
	}
	return &tt, nil
}
