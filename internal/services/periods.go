package services

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

const classTimesURL = "https://jwc.sjtu.edu.cn/info/1041/1110.htm"

type PeriodBlock struct {
	First int    `json:"firstPeriod"`
	Last  int    `json:"lastPeriod"`
	Start string `json:"startTime"`
	End   string `json:"endTime"`
}

func (p PeriodBlock) text() string {
	label := strconv.Itoa(p.First)
	if p.Last != p.First {
		label += "–" + strconv.Itoa(p.Last)
	}
	return "第" + label + "节  " + p.Start + "–" + p.End
}

// The registrar lists only a combined evening block for periods 11–13.
var classTimes = [...]PeriodBlock{
	{1, 1, "08:00", "08:45"}, {2, 2, "08:55", "09:40"},
	{3, 3, "10:00", "10:45"}, {4, 4, "10:55", "11:40"},
	{5, 5, "12:00", "12:45"}, {6, 6, "12:55", "13:40"},
	{7, 7, "14:00", "14:45"}, {8, 8, "14:55", "15:40"},
	{9, 9, "16:00", "16:45"}, {10, 10, "16:55", "17:40"},
	{11, 11, "18:00", "18:45"}, {12, 12, "18:55", "19:40"},
	{11, 13, "18:00", "20:20"},
}

var periodPattern = regexp.MustCompile(`^第? *([0-9]{1,2})(?: *[-~—–至] *([0-9]{1,2}))? *节?$`)

func parsePeriods(raw string) (PeriodBlock, bool) {
	m := periodPattern.FindStringSubmatch(NormalizeSearch(strings.TrimSpace(raw)))
	if m == nil {
		return PeriodBlock{}, false
	}
	first, _ := strconv.Atoi(m[1])
	last := first
	if m[2] != "" {
		last, _ = strconv.Atoi(m[2])
	}
	if first < 1 || last < first || last > 13 || last == 13 && first != 11 {
		return PeriodBlock{}, false
	}
	return PeriodBlock{first, last, classTimes[first-1].Start, classTimes[last-1].End}, true
}

type ClassTimesResult struct {
	Items []PeriodBlock `json:"items"`
	URL   string        `json:"url"`
	Note  string        `json:"note"`
}

func ClassTimes() (ClassTimesResult, string) {
	out := ClassTimesResult{
		Items: classTimes[:], URL: classTimesURL,
		Note: "上海时间，按教务处公布的常规上课时间整理。第 13 节仅见于晚间三节连上。特殊安排以课程通知为准。",
	}
	return out, FormatRows(out.Items, nil, PeriodBlock.text) + "\n" + out.Note + "\n" + out.URL
}

type FreePeriodsQuery struct {
	Graduate bool   `json:"graduate,omitempty" jsonschema:"默认按登录身份查询，教师查本人授课安排。学生可传 true 指定研究生平台。"`
	Date     string `json:"date,omitempty" jsonschema:"上海日期 YYYY-MM-DD、today 或 tomorrow，省略为今天。"`
	Semester string `json:"semester,omitempty" jsonschema:"学期，如 2026-2027-1。默认按内置校历的学期，假期及未收录日期按上海月份推算。"`
}

type FreePeriodsResult struct {
	Teacher            bool          `json:"teacher,omitempty"`
	Graduate           bool          `json:"graduate,omitempty"`
	Date               string        `json:"date"`
	Semester           string        `json:"semester"`
	Week               int           `json:"week"`
	Weekday            int           `json:"weekday"`
	Scheduled          int           `json:"scheduled"`
	ReferenceScheduled *int          `json:"referenceScheduled,omitempty"`
	NoticeURL          string        `json:"noticeUrl,omitempty"`
	Items              []PeriodBlock `json:"items"`
	Note               string        `json:"note"`
	URL                string        `json:"url"`
}

func (c *Client) FreePeriods(ctx context.Context, q FreePeriodsQuery) (*FreePeriodsResult, string, error) {
	if q.Date == "" {
		q.Date = "today"
	}
	tt, err := c.FetchTimetable(ctx, TimetableQuery{Date: q.Date, Semester: q.Semester, Graduate: q.Graduate})
	if err != nil {
		return nil, "", err
	}
	out := &FreePeriodsResult{
		Teacher: tt.Teacher, Graduate: tt.Graduate,
		Date: tt.Date, Semester: tt.Semester, Week: tt.Week, Weekday: tt.Weekday, Scheduled: len(tt.Items),
		Items: []PeriodBlock{}, URL: classTimesURL,
		Note: "仅列本人" + tt.title() + "第 1 至 12 节未排课的连续节次，起止时间含课间。考试、实践课、临时调课和个人安排需另查。",
	}
	if tt.Graduate {
		out.URL = "https://www.gs.sjtu.edu.cn/post/detail/Z3MzNjY"
	}
	if tt.Teacher {
		out.Note += "不含监考及研究生教学安排。"
	}
	var busy [14]bool
	mark := func(date string, items []TimetableItem) error {
		for _, course := range items {
			if course.Date != date {
				return core.NewFailure(core.ErrWrongDate)
			}
			p, ok := parsePeriods(course.Periods)
			if !ok {
				return teachingError(core.ErrInvalidData, "课表中有无法识别的节次，请查原课表确认空档。")
			}
			for i := p.First; i <= p.Last; i++ {
				busy[i] = true
			}
		}
		return nil
	}
	if err := mark(tt.Date, tt.Items); err != nil {
		return nil, "", err
	}
	if a := tt.Adjustment; a != nil {
		out.NoticeURL = a.URL
		out.Note = a.Note + out.Note
		if a.ReferenceDate != "" {
			if err := mark(a.ReferenceDate, a.Items); err != nil {
				return nil, "", err
			}
			out.ReferenceScheduled = new(len(a.Items))
			out.Note += "空档取当天原课表和调课参考表中均未排课的节次。"
		}
	}
	for i := 1; i <= 12; {
		if busy[i] {
			i++
			continue
		}
		first := i
		for i <= 12 && !busy[i] {
			i++
		}
		out.Items = append(out.Items, PeriodBlock{first, i - 1, classTimes[first-1].Start, classTimes[i-2].End})
	}
	if out.Scheduled == 0 {
		out.Note = "未返回当天排课记录，请核对学期。" + out.Note
	}
	body := FormatRows(out.Items, nil, PeriodBlock.text)
	if len(out.Items) == 0 {
		body = "第 1 至 12 节均已排课。"
		if out.ReferenceScheduled != nil {
			body = "当天与参考课表之间没有共同空档。"
		}
	}
	text := fmt.Sprintf("%s  第 %d 周  %s  %s\n%s\n%s\n%s", out.Semester, out.Week, out.Date, dayLabel(out.Weekday), body, out.Note, out.URL)
	if out.NoticeURL != "" {
		text += "\n" + out.NoticeURL
	}
	return out, text, nil
}
