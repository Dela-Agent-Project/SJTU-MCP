package teaching

import (
	"context"
	"crypto/sha256"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	ics "github.com/arran4/golang-ical"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

type ExamCalendarQuery struct {
	Semester    string `json:"semester,omitempty" jsonschema:"学期，如 2026-2027-1。默认当前学期，末位 1 秋、2 春、3 夏。"`
	ConfirmSave bool   `json:"confirmSave" jsonschema:"先告知用户课名、考试时间和考场会以明文保存，取得本次确认后传 true。"`
}

var examTimeRange = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})\s*\(\s*(\d{1,2}:\d{2})\s*[-~—–至]\s*(\d{1,2}:\d{2})\s*\)$`)

func (c *Client) ExportExamCalendar(ctx context.Context, q ExamCalendarQuery) (*account.CalendarExport, string, error) {
	if !q.ConfirmSave {
		return nil, "", shared.Failure(core.ErrUsage, "文件会明文保存课名、考试时间和考场。请先取得用户对本次保存的确认。")
	}
	term, form, err := c.term(q.Semester)
	if err != nil {
		return nil, "", err
	}
	year, _ := strconv.Atoi(term[:4])
	if year < 2000 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	// Keep all pages under one login. Do not write a partial calendar if
	// the server rotates accounts, returns a repeated page or changes the count.
	rows, err := withTeaching(ctx, c, "export_sjtu_exam_calendar", false, func(s teachingSession) ([]teachingRow, error) {
		var rows []teachingRow
		pages, total := 1, 0
		for page := 1; page <= pages; page++ {
			g, err := s.examPage(term, form, &page)
			if err != nil {
				return nil, err
			}
			if page == 1 {
				total, pages = *g.Total, *g.Pages
				if total == 0 && pages <= 1 && len(g.Items) == 0 {
					return nil, nil
				}
			}
			if *g.Total != total || *g.Pages != pages || pages < 1 || pages > 20 || len(g.Items) < 1 || len(g.Items) > 30 || len(rows)+len(g.Items) > total {
				return nil, core.NewFailure(core.ErrPagination)
			}
			rows = append(rows, g.Items...)
		}
		if len(rows) != total {
			return nil, core.NewFailure(core.ErrPagination)
		}
		return rows, nil
	})
	if err != nil {
		return nil, "", err
	}

	cal := ics.NewCalendar()
	now := c.Time().UTC()
	undated, withoutRoom := 0, 0
	seen := map[[32]byte]bool{}
	badTime := shared.Failure(core.ErrInvalidData, "有考试的日期或起止时间无法确认，未创建文件。请查看教务网的原始考试安排。")
	for _, row := range rows {
		name := shared.CleanField(row.text("kcmc"))
		if name == "" {
			name = shared.CleanField(row.text("ksmc"))
		}
		if name == "" {
			return nil, "", core.NewFailure(core.ErrInvalidData)
		}
		raw, ok := row["kssj"].(string)
		if !ok && row["kssj"] != nil {
			return nil, "", badTime
		}
		slot := shared.NormalizeSearch(strings.TrimSpace(raw))
		var start, end time.Time
		switch slot {
		case "", "待定", "未安排", "未公布":
			slot = ""
		default:
			m := examTimeRange.FindStringSubmatch(slot)
			if m == nil {
				return nil, "", badTime
			}
			var e1, e2 error
			start, e1 = time.ParseInLocation("2006-01-02 15:04", m[1]+" "+m[2], shared.Shanghai)
			end, e2 = time.ParseInLocation("2006-01-02 15:04", m[1]+" "+m[3], shared.Shanghai)
			if e1 != nil || e2 != nil || !end.After(start) || start.Year() < year || start.Year() > year+1 {
				return nil, "", badTime
			}
			slot = start.Format(time.RFC3339) + "/" + end.Format(time.RFC3339)
		}
		key := strings.Join([]string{"exam", term, name, row.text("kch"), row.text("jxbmc"), row.text("ksmc"), slot}, "\x00")
		id := sha256.Sum256([]byte(key))
		if seen[id] {
			return nil, "", shared.Failure(core.ErrInvalidData, "考试列表含重复场次，请核对原始安排。未创建文件。")
		}
		seen[id] = true
		if slot == "" {
			undated++
			continue
		}
		event := cal.AddEvent(fmt.Sprintf("%x@sjtu-mcp.local", id))
		event.SetClass(ics.ClassificationPrivate)
		event.SetDtStampTime(now)
		event.SetStartAt(start.UTC())
		event.SetEndAt(end.UTC())
		event.SetSummary("考试  " + name)
		room := shared.CleanField(row.text("cdmc"))
		if room == "" || room == "待定" || room == "未安排" || room == "未公布" {
			withoutRoom++
			room = ""
		}
		if location := strings.TrimSpace(shared.CleanField(row.text("cdxqmc")) + " " + room); location != "" {
			event.SetLocation(location)
		}
	}
	note := fmt.Sprintf("%s 学期已公布的考试。%d 条时间待定未导出，已导出项中 %d 条缺考场信息。考前请核对教务网和课程通知。", term, undated, withoutRoom)
	return c.SaveCalendar(ctx, cal, "exams-"+term, note)
}

type TimetableCalendarQuery struct {
	Graduate    bool   `json:"graduate,omitempty" jsonschema:"默认按登录身份导出，教师导出本人授课课表。学生可传 true 指定研究生平台。"`
	Week        any    `json:"week" jsonschema:"必填。教学周数 1 至 30、current、next 或 all。all 按全学期常规周次展开。"`
	Semester    string `json:"semester,omitempty" jsonschema:"学期，如 2026-2027-1。默认按内置校历的学期，假期及未收录日期按上海月份推算。"`
	ConfirmSave bool   `json:"confirmSave" jsonschema:"先告知文件含明文课名、时间和教室。仅在用户同意本次保存后传 true。"`
}

var weekSegment = regexp.MustCompile(`^([0-9]{1,2})(?: *[-~—–至] *([0-9]{1,2}))? *(周)?(?: *\(([单双])周?\))?$`)

// Parse each parity suffix independently. An unrecognized expression must
// not silently turn an alternating class into a weekly class.
func calendarWeeks(raw string) ([]int, error) {
	var included [31]bool
	bad := shared.Failure(core.ErrInvalidData, "课表中有无法确认的周次，请改用指定教学周导出。")
	// In 1-4,6-8周(单) the trailing suffix qualifies both ranges.
	parts := strings.Split(strings.ReplaceAll(shared.NormalizeSearch(raw), "、", ","), ",")
	var parity string
	for i := len(parts) - 1; i >= 0; i-- {
		m := weekSegment.FindStringSubmatch(strings.TrimSpace(parts[i]))
		if m == nil {
			return nil, bad
		}
		if m[3] != "" || m[4] != "" {
			parity = m[4]
		}
		start, _ := strconv.Atoi(m[1])
		end := start
		if m[2] != "" {
			end, _ = strconv.Atoi(m[2])
		}
		if start < 1 || start > end || end > 30 {
			return nil, bad
		}
		added := false
		for w := start; w <= end; w++ {
			if parity == "单" && w%2 == 0 || parity == "双" && w%2 != 0 {
				continue
			}
			included[w] = true
			added = true
		}
		if !added {
			return nil, bad
		}
	}
	var weeks []int
	for w, ok := range included {
		if ok {
			weeks = append(weeks, w)
		}
	}
	return weeks, nil
}

func (c *Client) ExportTimetableCalendar(ctx context.Context, q TimetableCalendarQuery) (*account.CalendarExport, string, error) {
	if !q.ConfirmSave {
		return nil, "", shared.Failure(core.ErrUsage, "文件将明文保存课名、时间和教室。请先取得用户对本次保存的确认。")
	}
	if q.Week == nil || q.Week == "" {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	query := TimetableQuery{Semester: q.Semester, Week: q.Week, Graduate: q.Graduate}
	if q.Week == "all" {
		query.Week = nil
	}
	if _, err := validateTimetableQuery(query); err != nil {
		return nil, "", err
	}
	now := c.Time()
	var firstMonday time.Time
	tt, err := withTeaching(ctx, c, "export_sjtu_timetable_calendar", q.Graduate, func(s teachingSession) (*Timetable, error) {
		tt, err := s.timetable(query, now)
		if err != nil {
			return nil, err
		}
		if tt.Graduate || tt.Teacher {
			firstMonday = tt.firstMonday
			if firstMonday.IsZero() && len(tt.Items) > 0 {
				return nil, shared.Failure(core.ErrWrongDate, tt.title()+"无法确认第一周周一，未创建日历。")
			}
		} else if tt.Week == 0 && len(tt.Items) > 0 {
			first, err := s.fetchRawSchedule(tt.Semester, 1)
			if err != nil {
				return nil, err
			}
			firstMonday, err = teachingMonday(first.RQAZCList)
			if err != nil {
				return nil, err
			}
		}
		return tt, nil
	})
	if err != nil {
		return nil, "", err
	}
	cal := ics.NewCalendar()
	seen := map[[32]byte]bool{}
	for _, course := range tt.Items {
		if course.StartTime == "" || course.EndTime == "" {
			return nil, "", shared.Failure(core.ErrInvalidData, "课表中有时间未定或无法识别的节次，未创建日历。")
		}
		dates := []string{course.Date}
		if tt.Week == 0 {
			weeks, err := calendarWeeks(course.Weeks)
			if err != nil {
				if tt.Teacher {
					return nil, "", shared.Failure(core.ErrInvalidData, "授课周次无法识别，未创建日历。请到教务网核对教师课表。")
				}
				return nil, "", err
			}
			dates = nil
			for _, w := range weeks {
				date := firstMonday.AddDate(0, 0, (w-1)*7+course.Weekday-1).Format(time.DateOnly)
				if tt.Teacher {
					date = tt.teacherDate(w, course.Weekday)
				}
				dates = append(dates, date)
			}
		}
		for _, date := range dates {
			if tt.Teacher && date == "" {
				return nil, "", shared.Failure(core.ErrWrongDate, "有授课日期无法从校历确认，未创建日历。请核对学期和周次。")
			}
			start, e1 := time.ParseInLocation("2006-01-02 15:04", date+" "+course.StartTime, shared.Shanghai)
			end, e2 := time.ParseInLocation("2006-01-02 15:04", date+" "+course.EndTime, shared.Shanghai)
			if e1 != nil || e2 != nil || !end.After(start) || int(start.Weekday()) != course.Weekday%7 || start.Year() < 2000 || start.Year() > 9999 {
				return nil, "", core.NewFailure(core.ErrWrongDate)
			}
			location := strings.TrimSpace(course.Campus + " " + course.Classroom)
			key := strings.Join([]string{tt.Semester, course.CourseName, course.CourseCode, course.ClassName, date, course.StartTime, course.EndTime, location}, "\x00")
			id := sha256.Sum256([]byte(key))
			if seen[id] {
				continue
			}
			if len(seen) >= 3000 {
				return nil, "", core.NewFailure(core.ErrInvalidData)
			}
			seen[id] = true
			event := cal.AddEvent(fmt.Sprintf("%x@sjtu-mcp.local", id))
			event.SetClass(ics.ClassificationPrivate)
			event.SetDtStampTime(now.UTC())
			event.SetStartAt(start.UTC())
			event.SetEndAt(end.UTC())
			event.SetSummary(course.CourseName)
			if location != "" {
				event.SetLocation(location)
			}
		}
	}
	name := "timetable-" + tt.Semester
	note := tt.Semester + " 学期常规课表，按第 1 周周一及课程周次推算，停调课需另查。"
	if tt.Week > 0 {
		name += fmt.Sprintf("-week-%d", tt.Week)
		note = fmt.Sprintf("%s 学期第 %d 周课表。", tt.Semester, tt.Week)
	}
	if tt.Graduate {
		name = "graduate-" + name
		note = "研究生课表，" + note
	}
	if tt.Teacher {
		name = "teacher-" + name
		note = tt.title() + "，日期按校历推算。" + note
	}
	note += fmt.Sprintf("不含考试和单列的实践课（本次返回 %d 条实践课记录）。", len(tt.Practice))
	return c.SaveCalendar(ctx, cal, name, note)
}
