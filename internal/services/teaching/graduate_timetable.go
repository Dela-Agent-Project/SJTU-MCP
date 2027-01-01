package teaching

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/jwc"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

func graduateRows(raw []byte, key, term string) ([]teachingRow, error) {
	var response struct {
		Code  json.Number `json:"code"`
		Datas map[string]struct {
			Rows  []teachingRow `json:"rows"`
			Total flexInt       `json:"totalSize"`
		} `json:"datas"`
	}
	bad := shared.Failure(core.ErrInvalidData, "研究生课表数据不完整，请到研究生应用管理平台核对。")
	if json.Unmarshal(raw, &response) != nil || response.Code != "0" {
		return nil, bad
	}
	data := response.Datas[key]
	if data.Rows == nil || data.Total.val > len(data.Rows) {
		return nil, bad
	}
	for _, row := range data.Rows {
		if row == nil || row.text("XNXQDM") != "" && row.text("XNXQDM") != term {
			return nil, bad
		}
	}
	return data.Rows, nil
}

// SCSKRQ is the first meeting of the entire class, even if it meets on several days.
func graduateMonday(courses map[string]teachingRow, firstOffsets map[string]int) time.Time {
	var monday time.Time
	for id, offset := range firstOffsets {
		date := courses[id].text("SCSKRQ")
		if len(date) < len(time.DateOnly) {
			continue
		}
		first, err := time.Parse(time.DateOnly, date[:len(time.DateOnly)])
		if err != nil {
			continue
		}
		start := first.AddDate(0, 0, -offset)
		if start.Weekday() != time.Monday || !monday.IsZero() && !start.Equal(monday) {
			return time.Time{}
		}
		monday = start
	}
	return monday
}

// Keep the exact teaching weeks in a form shared with the calendar exporter.
func graduateWeeks(mask string) string {
	var ranges []string
	for i := 0; i < len(mask); i++ {
		if mask[i] != '1' {
			continue
		}
		first := i
		for i+1 < len(mask) && mask[i+1] == '1' {
			i++
		}
		label := strconv.Itoa(first + 1)
		if first != i {
			label += "-" + strconv.Itoa(i+1)
		}
		ranges = append(ranges, label)
	}
	return strings.Join(ranges, ",") + "周"
}

func graduateSemesterCode(semester string) string {
	// The portal identifies fall, spring and summer by their starting year and month.
	term := semester[:4] + "09"
	switch semester[10] {
	case '2':
		term = semester[5:9] + "02"
	case '3':
		term = semester[5:9] + "06"
	}
	return term
}

func graduateTimetable(s teachingSession, tt Timetable, anchor string) (*Timetable, error) {
	term := graduateSemesterCode(tt.Semester)
	schedule, details, err := core.GraduateTimetable(s.ctx, s.client, s.jar, term)
	if core.IsFailureCode(err, core.ErrExpired) && s.jar.Role == core.RoleGraduate {
		return nil, shared.Failure(core.ErrExpired, "研究生登录已失效。请以研究生身份重新连接，或运行 sjtu-mcp login --role graduate。")
	}
	if err != nil {
		return nil, err
	}
	rows, err := graduateRows(schedule, "xspkjgcx", term)
	if err != nil {
		return nil, err
	}
	courseRows, err := graduateRows(details, "xsjxrwcx", term)
	if err != nil {
		return nil, err
	}
	courses := make(map[string]teachingRow, len(courseRows))
	for _, row := range courseRows {
		courses[row.text("BJDM")] = row
	}

	type meeting struct {
		class, mask, room, teacher string
		name, code, className      string
		weekday                    int
	}
	type period struct {
		first, last int
	}
	groups := make(map[meeting][]period)
	var order []meeting
	firstOffsets := make(map[string]int)
	for _, row := range rows {
		// Theses and other unscheduled activities do not occupy a period.
		if row.text("XQ") == "" && row.text("KSJCDM") == "" && row.text("JSJCDM") == "" {
			if row.text("BJDM") == "" && row.text("KCMC") == "" {
				return nil, shared.Failure(core.ErrInvalidData, "研究生课表返回了无法识别的排课记录。")
			}
			continue
		}
		day, _ := strconv.Atoi(row.text("XQ"))
		first, _ := strconv.Atoi(row.text("KSJCDM"))
		last, _ := strconv.Atoi(row.text("JSJCDM"))
		id := row.text("BJDM")
		mask, _ := row["ZCBH"].(string)
		start := strings.IndexByte(mask, '1')
		if id == "" || day < 1 || day > 7 || first < 1 || last < first || last > 20 ||
			start < 0 || strings.LastIndexByte(mask, '1') >= 30 || strings.Trim(mask, "01") != "" {
			return nil, shared.Failure(core.ErrInvalidData, "研究生课表中有无法识别的星期、节次或周次，请到原平台核对。")
		}
		offset := start*7 + day - 1
		if previous, ok := firstOffsets[id]; !ok || offset < previous {
			firstOffsets[id] = offset
		}
		course := courses[id]
		key := meeting{
			class: id, mask: mask, room: row.text("JASMC"), teacher: row.text("JSXM"), weekday: day,
			name:      shared.CleanField(cmp.Or(course.text("KCMC"), row.text("KCMC"))),
			code:      shared.CleanField(cmp.Or(course.text("KCDM"), row.text("KCDM"))),
			className: shared.CleanField(cmp.Or(course.text("BJMC"), row.text("BJMC"))),
		}
		if key.name == "" {
			return nil, shared.Failure(core.ErrInvalidData, "研究生课表缺少课程名称，请到原平台核对。")
		}
		if len(groups[key]) == 0 {
			order = append(order, key)
		}
		groups[key] = append(groups[key], period{first, last})
	}

	tt.firstMonday = graduateMonday(courses, firstOffsets)
	if anchor != "" {
		date, err := time.Parse(time.DateOnly, anchor)
		if err != nil || tt.firstMonday.IsZero() || date.Before(tt.firstMonday) || !date.Before(tt.firstMonday.AddDate(0, 0, 30*7)) {
			return nil, shared.Failure(core.ErrWrongDate, "研究生课表无法确认这一天，请核对学期或指定教学周查询。")
		}
		tt.Week = int(date.Sub(tt.firstMonday)/(7*24*time.Hour)) + 1
		if tt.Date != "" {
			tt.Weekday = (int(date.Weekday())+6)%7 + 1
		}
	}
	for _, key := range order {
		if tt.Weekday != 0 && tt.Weekday != key.weekday || tt.Week != 0 && (tt.Week > len(key.mask) || key.mask[tt.Week-1] != '1') {
			continue
		}
		course := courses[key.class]
		item := TimetableItem{
			CourseName: key.name, CourseCode: key.code,
			ClassName: key.className, Campus: shared.CleanField(course.text("XQDM_DISPLAY")),
			Weekday: key.weekday, Weeks: graduateWeeks(key.mask), Classroom: shared.CleanField(key.room),
			Teacher: shared.CleanField(cmp.Or(course.text("RKJS"), key.teacher)),
		}
		if tt.Week != 0 && !tt.firstMonday.IsZero() {
			item.Date = tt.firstMonday.AddDate(0, 0, (tt.Week-1)*7+key.weekday-1).Format(time.DateOnly)
		}
		periods := groups[key]
		slices.SortFunc(periods, func(a, b period) int { return a.first - b.first })
		for len(periods) > 0 {
			p := periods[0]
			periods = periods[1:]
			for len(periods) > 0 && periods[0].first <= p.last+1 {
				p.last = max(p.last, periods[0].last)
				periods = periods[1:]
			}
			item.Periods = fmt.Sprintf("%d节", p.first)
			if p.first != p.last {
				item.Periods = fmt.Sprintf("%d-%d节", p.first, p.last)
			}
			block, _ := jwc.ParsePeriods(item.Periods)
			item.StartTime, item.EndTime = block.Start, block.End
			tt.Items = append(tt.Items, item)
		}
	}
	sortTimetableItems(tt.Items)
	return &tt, nil
}
