package services

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	ics "github.com/arran4/golang-ical"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

type CanvasCalendarQuery struct {
	Course      int    `json:"course,omitempty" jsonschema:"可选课程编号，省略时查询当前学生身份有效的课程。"`
	Start       string `json:"start,omitempty" jsonschema:"上海日期 YYYY-MM-DD，默认今天。"`
	Days        int    `json:"days,omitempty" jsonschema:"含起始日，1 至 90 天，默认 7。"`
	Query       string `json:"query,omitempty" jsonschema:"按课程名或作业名筛选。"`
	ConfirmSave bool   `json:"confirmSave" jsonschema:"告知文件会明文保存课程名、作业名和截止时间并获得本次确认后传 true。"`
}

func (c *Client) ExportCanvasCalendar(ctx context.Context, q CanvasCalendarQuery) (*CalendarExport, string, error) {
	if !q.ConfirmSave {
		return nil, "", &core.Failure{Code: core.ErrUsage, Message: "文件会明文保存课程名、作业名和截止时间。请先取得用户对本次保存的确认。"}
	}
	results, err := c.collectCanvasDeadlines(ctx, CanvasDeadlinesQuery{
		CanvasListQuery: CanvasListQuery{Course: q.Course, Query: q.Query}, Start: q.Start, Days: q.Days,
	})
	if err != nil {
		return nil, "", err
	}
	if results.Total > 3000 {
		return nil, "", &core.Failure{Code: core.ErrUsage, Message: "匹配超过 3000 项，请缩短日期范围或指定课程。"}
	}
	cal := ics.NewCalendar()
	now := c.now().UTC()
	for _, deadline := range results.Items {
		due, err := time.Parse(time.RFC3339, deadline.DueAt)
		if err != nil || due.UTC().Year() < 1 || due.UTC().Year() > 9999 {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		// A deadline is an instant, not a time block. RFC 5545 permits a
		// DATE-TIME start without DTEND or DURATION for this purpose.
		event := cal.AddEvent(fmt.Sprintf("canvas-%d-%d@sjtu-mcp.local", deadline.CourseID, deadline.ID))
		event.SetDtStampTime(now)
		event.SetClass(ics.ClassificationPrivate)
		event.SetTimeTransparency(ics.TransparencyTransparent)
		event.SetStartAt(due.UTC())
		event.SetSummary("截止  " + strings.TrimSpace(deadline.Course+"  "+deadline.Name))
	}
	note := fmt.Sprintf("上海日期 %s 至 %s，包含已提交作业。已查 %d 门课程，共 %d 项未设截止时间（筛选前）。", results.Start, results.End, results.Checked, results.Undated)
	if len(results.Skipped) > 0 {
		note += fmt.Sprintf("结果不完整，未查到的课程编号 %v。", results.Skipped)
	}
	return c.saveCalendar(ctx, cal, "canvas-"+results.Start+"-"+results.End, note)
}

type ExamCalendarQuery struct {
	Semester    string `json:"semester,omitempty" jsonschema:"学期，如 2026-2027-1。默认当前学期，末位 1 秋、2 春、3 夏。"`
	ConfirmSave bool   `json:"confirmSave" jsonschema:"先告知用户课名、考试时间和考场会以明文保存，取得本次确认后传 true。"`
}

var examTimeRange = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})\s*\(\s*(\d{1,2}:\d{2})\s*[-~—–至]\s*(\d{1,2}:\d{2})\s*\)$`)

func (c *Client) ExportExamCalendar(ctx context.Context, q ExamCalendarQuery) (*CalendarExport, string, error) {
	if !q.ConfirmSave {
		return nil, "", teachingError(core.ErrUsage, "文件会明文保存课名、考试时间和考场。请先取得用户对本次保存的确认。")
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
	rows, err := core.WithTeachingSession(ctx, c.Store, func(jar *core.CookieJar) ([]teachingRow, error) {
		if jar.Role == core.RoleGraduate {
			return nil, teachingError(core.ErrDenied, "研究生考试暂不支持导出日历，请使用 exam_schedule 或 sjtu-mcp exams 查询。")
		}
		s := teachingSession{ctx, c.httpClient(), jar}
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
	now := c.now().UTC()
	undated, withoutRoom := 0, 0
	seen := map[[32]byte]bool{}
	badTime := teachingError(core.ErrInvalidData, "有考试的日期或起止时间无法确认，未创建文件。请查看教务网的原始考试安排。")
	for _, row := range rows {
		name := CleanField(row.text("kcmc"))
		if name == "" {
			name = CleanField(row.text("ksmc"))
		}
		if name == "" {
			return nil, "", core.NewFailure(core.ErrInvalidData)
		}
		raw, ok := row["kssj"].(string)
		if !ok && row["kssj"] != nil {
			return nil, "", badTime
		}
		slot := NormalizeSearch(strings.TrimSpace(raw))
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
			start, e1 = time.ParseInLocation("2006-01-02 15:04", m[1]+" "+m[2], shanghaiLoc)
			end, e2 = time.ParseInLocation("2006-01-02 15:04", m[1]+" "+m[3], shanghaiLoc)
			if e1 != nil || e2 != nil || !end.After(start) || start.Year() < year || start.Year() > year+1 {
				return nil, "", badTime
			}
			slot = start.Format(time.RFC3339) + "/" + end.Format(time.RFC3339)
		}
		key := strings.Join([]string{"exam", term, name, row.text("kch"), row.text("jxbmc"), row.text("ksmc"), slot}, "\x00")
		id := sha256.Sum256([]byte(key))
		if seen[id] {
			return nil, "", teachingError(core.ErrInvalidData, "考试列表含重复场次，请核对原始安排。未创建文件。")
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
		room := CleanField(row.text("cdmc"))
		if room == "" || room == "待定" || room == "未安排" || room == "未公布" {
			withoutRoom++
			room = ""
		}
		if location := strings.TrimSpace(CleanField(row.text("cdxqmc")) + " " + room); location != "" {
			event.SetLocation(location)
		}
	}
	note := fmt.Sprintf("%s 学期已公布的考试。%d 条时间待定未导出，已导出项中 %d 条缺考场信息。考前请核对教务网和课程通知。", term, undated, withoutRoom)
	return c.saveCalendar(ctx, cal, "exams-"+term, note)
}

type TimetableCalendarQuery struct {
	Graduate    bool   `json:"graduate,omitempty" jsonschema:"默认按登录身份导出，教师导出本人授课课表。学生可传 true 指定研究生平台。"`
	Week        any    `json:"week" jsonschema:"必填。教学周数 1 至 30、current、next 或 all。all 按全学期常规周次展开。"`
	Semester    string `json:"semester,omitempty" jsonschema:"学期，如 2026-2027-1。默认按内置校历的学期，假期及未收录日期按上海月份推算。"`
	ConfirmSave bool   `json:"confirmSave" jsonschema:"先告知文件含明文课名、时间和教室。仅在用户同意本次保存后传 true。"`
}

type CalendarExport struct {
	Path   string `json:"path"`
	Events int    `json:"events"`
	Note   string `json:"note"`
}

func (c *Client) saveCalendar(ctx context.Context, cal *ics.Calendar, name, note string) (*CalendarExport, string, error) {
	n := len(cal.Events())
	if n == 0 {
		return nil, "", &core.Failure{Code: core.ErrNotFound, Message: "范围内没有可导出的日程，未创建文件。" + note}
	}
	cal.SetProductId("-//SJTU-MCP//Local Calendar//ZH")
	var buf bytes.Buffer
	if err := cal.SerializeTo(&buf, ics.WithNewLine("\r\n")); err != nil || buf.Len() > 8<<20 {
		return nil, "", core.NewFailure(core.ErrInvalidData)
	}
	path, err := c.saveDownload(ctx, localAttachmentFilename(name+".ics"), buf.Bytes())
	if err != nil {
		return nil, "", err
	}
	out := &CalendarExport{Path: path, Events: n, Note: note + " 文件含个人日程，请保存在私密位置。导入后不会自动更新。"}
	return out, fmt.Sprintf("已导出 %d 条日程到 %s\n%s", n, path, out.Note), nil
}

var weekSegment = regexp.MustCompile(`^([0-9]{1,2})(?: *[-~—–至] *([0-9]{1,2}))? *(周)?(?: *\(([单双])周?\))?$`)

// Parse each parity suffix independently. An unrecognized expression must
// not silently turn an alternating class into a weekly class.
func calendarWeeks(raw string) ([]int, error) {
	var included [31]bool
	bad := teachingError(core.ErrInvalidData, "课表中有无法确认的周次，请改用指定教学周导出。")
	// In 1-4,6-8周(单) the trailing suffix qualifies both ranges.
	parts := strings.Split(strings.ReplaceAll(NormalizeSearch(raw), "、", ","), ",")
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

func (c *Client) ExportTimetableCalendar(ctx context.Context, q TimetableCalendarQuery) (*CalendarExport, string, error) {
	if !q.ConfirmSave {
		return nil, "", teachingError(core.ErrUsage, "文件将明文保存课名、时间和教室。请先取得用户对本次保存的确认。")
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
	now := c.now()
	var firstMonday time.Time
	tt, err := core.WithTeachingSession(ctx, c.Store, func(jar *core.CookieJar) (*Timetable, error) {
		tt, err := FetchTimetableWithJar(ctx, c.httpClient(), jar, query, now)
		if err != nil {
			return nil, err
		}
		if tt.Graduate || tt.Teacher {
			firstMonday = tt.firstMonday
			if firstMonday.IsZero() && len(tt.Items) > 0 {
				return nil, teachingError(core.ErrWrongDate, tt.title()+"无法确认第一周周一，未创建日历。")
			}
		} else if tt.Week == 0 && len(tt.Items) > 0 {
			first, err := fetchRawSchedule(ctx, c.httpClient(), jar, tt.Semester, 1)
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
			return nil, "", teachingError(core.ErrInvalidData, "课表中有时间未定或无法识别的节次，未创建日历。")
		}
		dates := []string{course.Date}
		if tt.Week == 0 {
			weeks, err := calendarWeeks(course.Weeks)
			if err != nil {
				if tt.Teacher {
					return nil, "", teachingError(core.ErrInvalidData, "授课周次无法识别，未创建日历。请到教务网核对教师课表。")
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
				return nil, "", teachingError(core.ErrWrongDate, "有授课日期无法从校历确认，未创建日历。请核对学期和周次。")
			}
			start, e1 := time.ParseInLocation("2006-01-02 15:04", date+" "+course.StartTime, shanghaiLoc)
			end, e2 := time.ParseInLocation("2006-01-02 15:04", date+" "+course.EndTime, shanghaiLoc)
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
	return c.saveCalendar(ctx, cal, name, note)
}
