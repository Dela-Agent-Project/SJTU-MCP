package canvas

import (
	"context"
	"fmt"
	"strings"
	"time"

	ics "github.com/arran4/golang-ical"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
)

type CanvasCalendarQuery struct {
	Course      int    `json:"course,omitempty" jsonschema:"可选课程编号，省略时查询当前学生身份有效的课程。"`
	Start       string `json:"start,omitempty" jsonschema:"上海日期 YYYY-MM-DD，默认今天。"`
	Days        int    `json:"days,omitempty" jsonschema:"含起始日，1 至 90 天，默认 7。"`
	Query       string `json:"query,omitempty" jsonschema:"按课程名或作业名筛选。"`
	ConfirmSave bool   `json:"confirmSave" jsonschema:"告知文件会明文保存课程名、作业名和截止时间并获得本次确认后传 true。"`
}

func (c *Client) ExportCanvasCalendar(ctx context.Context, q CanvasCalendarQuery) (*account.CalendarExport, string, error) {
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
	now := c.Time().UTC()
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
	return c.SaveCalendar(ctx, cal, "canvas-"+results.Start+"-"+results.End, note)
}
