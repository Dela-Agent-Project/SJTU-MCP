package teaching

import (
	"context"
	"fmt"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/jwc"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

type FreePeriodsQuery struct {
	Graduate bool   `json:"graduate,omitempty" jsonschema:"默认按登录身份查询，教师查本人授课安排。学生可传 true 指定研究生平台。"`
	Date     string `json:"date,omitempty" jsonschema:"上海日期 YYYY-MM-DD、today 或 tomorrow，省略为今天。"`
	Semester string `json:"semester,omitempty" jsonschema:"学期，如 2026-2027-1。默认按内置校历的学期，假期及未收录日期按上海月份推算。"`
}

type FreePeriodsResult struct {
	Teacher            bool              `json:"teacher,omitempty"`
	Graduate           bool              `json:"graduate,omitempty"`
	Date               string            `json:"date"`
	Semester           string            `json:"semester"`
	Week               int               `json:"week"`
	Weekday            int               `json:"weekday"`
	Scheduled          int               `json:"scheduled"`
	ReferenceScheduled *int              `json:"referenceScheduled,omitempty"`
	NoticeURL          string            `json:"noticeUrl,omitempty"`
	Items              []jwc.PeriodBlock `json:"items"`
	Note               string            `json:"note"`
	URL                string            `json:"url"`
}

func (c *Client) FreePeriods(ctx context.Context, q FreePeriodsQuery) (*FreePeriodsResult, string, error) {
	if q.Date == "" {
		q.Date = "today"
	}
	tt, err := c.fetchTimetable(ctx, "list_sjtu_free_periods", TimetableQuery{Date: q.Date, Semester: q.Semester, Graduate: q.Graduate})
	if err != nil {
		return nil, "", err
	}
	out := &FreePeriodsResult{
		Teacher: tt.Teacher, Graduate: tt.Graduate,
		Date: tt.Date, Semester: tt.Semester, Week: tt.Week, Weekday: tt.Weekday, Scheduled: len(tt.Items),
		Items: []jwc.PeriodBlock{}, URL: jwc.ClassTimesURL,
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
			p, ok := jwc.ParsePeriods(course.Periods)
			if !ok {
				return shared.Failure(core.ErrInvalidData, "课表中有无法识别的节次，请查原课表确认空档。")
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
		out.Items = append(out.Items, jwc.PeriodRange(first, i-1))
	}
	if out.Scheduled == 0 {
		out.Note = "未返回当天排课记录，请核对学期。" + out.Note
	}
	body := shared.FormatRows(out.Items, nil, jwc.PeriodBlock.Text)
	if len(out.Items) == 0 {
		body = "第 1 至 12 节均已排课。"
		if out.ReferenceScheduled != nil {
			body = "当天与参考课表之间没有共同空档。"
		}
	}
	text := fmt.Sprintf("%s  第 %d 周  %s  %s\n%s\n%s\n%s", out.Semester, out.Week, out.Date, shared.DayLabel(out.Weekday), body, out.Note, out.URL)
	if out.NoticeURL != "" {
		text += "\n" + out.NoticeURL
	}
	return out, text, nil
}
