package canvas

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

var canvasSectionCode = regexp.MustCompile(`^course_section_[1-9][0-9]*$`)

type CanvasEventsQuery struct {
	CanvasCourseQuery
	Start string `json:"start,omitempty" jsonschema:"上海日期 YYYY-MM-DD，默认今天。"`
	Days  int    `json:"days,omitempty" jsonschema:"从起始日算起 1 至 90 天，默认 7 天。"`
}

type CanvasEvent struct {
	ID       int    `json:"id"`
	Title    string `json:"title"`
	Location string `json:"location,omitempty"`
	Start    string `json:"start"`
	End      string `json:"end,omitempty"`
	AllDay   bool   `json:"allDay"`
}

func (c *Client) ListCanvasEvents(ctx context.Context, q CanvasEventsQuery) (CanvasPage[CanvasEvent], string, error) {
	if q.Start == "" {
		q.Start = shared.ShanghaiDay(c.Time())
	}
	start, err := time.ParseInLocation(time.DateOnly, q.Start, shared.Shanghai)
	days, daysErr := shared.ValidateLimit(q.Days, 7, 90)
	end := start.AddDate(0, 0, days)
	if q.Course < 1 || err != nil || daysErr != nil || start.Year() < 1 || end.Year() > 9999 {
		return CanvasPage[CanvasEvent]{}, "", core.NewFailure(core.ErrUsage)
	}
	code := fmt.Sprintf("course_%d", q.Course)
	params := url.Values{"context_codes[]": {code}, "type": {"event"}, "start_date": {start.UTC().Format(time.RFC3339)}, "end_date": {end.UTC().Format(time.RFC3339)}, "excludes[]": {"description", "child_events", "assignment"}}
	type event struct {
		ID                 int        `json:"id"`
		Context            string     `json:"context_code"`
		EffectiveContext   string     `json:"effective_context_code"`
		Hidden             bool       `json:"hidden"`
		AppointmentGroupID int        `json:"appointment_group_id"`
		Title              string     `json:"title"`
		Location           string     `json:"location_name"`
		Start              *time.Time `json:"start_at"`
		End                *time.Time `json:"end_at"`
		AllDay             bool       `json:"all_day"`
		Day                string     `json:"all_day_date"`
		State              string     `json:"workflow_state"`
	}
	page, err := canvasFetchPage(ctx, c, "calendar_events?"+params.Encode(), CanvasListQuery(q.CanvasCourseQuery), func(r event) (CanvasEvent, bool) {
		// Canvas can include personal reservations when filtering by course.
		if r.AppointmentGroupID > 0 {
			return CanvasEvent{}, true
		}
		// A section event belongs to the requested course only via its effective context.
		course := r.Context == code && (r.EffectiveContext == "" || r.EffectiveContext == code)
		section := r.EffectiveContext == code && canvasSectionCode.MatchString(r.Context)
		if r.ID < 1 || !course && !section {
			return CanvasEvent{}, false
		}
		if r.Hidden || r.State == "deleted" || r.State == "cancelled" {
			return CanvasEvent{}, true
		}
		it := CanvasEvent{ID: r.ID, Title: canvasContentText(shared.CleanField(r.Title)), Location: canvasContentText(shared.CleanField(r.Location)), Start: canvasLocalTime(r.Start), End: canvasLocalTime(r.End), AllDay: r.AllDay}
		if r.AllDay && r.Day != "" {
			if _, err := time.Parse(time.DateOnly, r.Day); err != nil {
				return CanvasEvent{}, false
			}
			it.Start, it.End = r.Day, ""
		} else if r.Start == nil || r.End != nil && r.End.Before(*r.Start) {
			return CanvasEvent{}, false
		}
		return it, it.Title != ""
	}, func(it CanvasEvent, needle string) bool {
		return it.ID != 0 && it.Start[:10] >= q.Start && it.Start[:10] < end.Format(time.DateOnly) && canvasTextMatches(it.Title+" "+it.Location, needle)
	})
	if err != nil {
		return CanvasPage[CanvasEvent]{}, "", err
	}
	text := shared.FormatRows(page.Items, page.NextPage, func(it CanvasEvent) string {
		when := it.Start
		if it.AllDay {
			when = it.Start[:10] + " 全天"
		} else if it.End != "" && it.Start != it.End {
			when += " 至 " + it.End
		}
		return fmt.Sprintf("[%d] %s  %s  %s", it.ID, when, it.Title, it.Location)
	})
	return page, "课程日历事件（上海时间，不含作业）\n" + text, nil
}
