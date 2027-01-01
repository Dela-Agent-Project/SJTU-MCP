package cli

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/jwc"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/teaching"
)

var oneTwoDigits = regexp.MustCompile(`^\d{1,2}$`)

func runExamsCommand(ctx context.Context, client *teaching.Client, args []string, streams IO) error {
	pf, err := parseStrictFlags(args, map[string]bool{"semester": true, "page": true}, map[string]bool{"export-ics": true, "graduate": true, "json": true, "help": true})
	if err != nil || len(pf.positionals) > 0 {
		return core.NewFailure(core.ErrUsage)
	}
	if pf.bools["help"] {
		h := HelpText()
		return writeOut(streams.Stdout, pf.bools["json"], map[string]string{"help": h}, h)
	}
	term, provided := pf.values["semester"]
	if provided && term == "" {
		return core.NewFailure(core.ErrUsage)
	}
	q := teaching.ExamScheduleQuery{Semester: term, Graduate: pf.bools["graduate"]}
	if q.Graduate && pf.bools["export-ics"] {
		return &core.Failure{Code: core.ErrUsage, Message: "研究生考试暂不支持导出日历，请使用 exams --graduate 查询。"}
	}
	if raw, ok := pf.values["page"]; ok {
		page, err := parsePosInt(raw)
		if err != nil || page > 10000 || pf.bools["export-ics"] {
			return core.NewFailure(core.ErrUsage)
		}
		q.Page = &page
	}
	if pf.bools["export-ics"] {
		data, text, err := client.ExportExamCalendar(ctx, teaching.ExamCalendarQuery{Semester: term, ConfirmSave: true})
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	}
	data, err := client.ExamSchedule(ctx, q)
	if err != nil {
		return err
	}
	items, ok := data["items"].([]map[string]any)
	if !ok {
		return core.NewFailure(core.ErrInvalidData)
	}
	var next *int
	if n, ok := data["nextPage"].(int); ok {
		next = &n
	}
	text := shared.FormatRows(items, next, func(item map[string]any) string {
		var parts []string
		for _, key := range []string{"courseName", "exam", "time", "campus", "room", "format", "assessment"} {
			if value := item[key]; value != nil && value != "" {
				parts = append(parts, fmt.Sprint(value))
			} else if key == "time" {
				parts = append(parts, "时间待定")
			}
		}
		return strings.Join(parts, "  ")
	})
	return writeOut(streams.Stdout, pf.bools["json"], data, fmt.Sprintf("%v 学期考试安排（上海时间）\n%s", data["semester"], text))
}

func runTimetableCommand(ctx context.Context, client *teaching.Client, args []string, streams IO) error {
	pf, err := parseStrictFlags(
		args,
		map[string]bool{"semester": true, "week": true, "weekday": true, "date": true},
		map[string]bool{"json": true, "today": true, "tomorrow": true, "help": true, "periods": true, "free": true, "export-ics": true, "graduate": true},
	)
	if err != nil || len(pf.positionals) > 0 {
		return core.NewFailure(core.ErrUsage)
	}
	if pf.bools["help"] {
		h := HelpText()
		return writeOut(streams.Stdout, pf.bools["json"], map[string]string{"help": h}, h)
	}
	for _, value := range pf.values {
		if value == "" {
			return core.NewFailure(core.ErrUsage)
		}
	}
	dateCount := 0
	if pf.values["date"] != "" {
		dateCount++
	}
	if pf.bools["today"] {
		dateCount++
	}
	if pf.bools["tomorrow"] {
		dateCount++
	}
	if dateCount > 1 {
		return core.NewFailure(core.ErrUsage)
	}

	var q teaching.TimetableQuery
	q.Graduate = pf.bools["graduate"]
	q.Semester = pf.values["semester"]
	if w, ok := pf.values["week"]; ok {
		if w == "current" || w == "next" || w == "all" && pf.bools["export-ics"] {
			q.Week = w
		} else {
			if !oneTwoDigits.MatchString(w) {
				return core.NewFailure(core.ErrUsage)
			}
			n, _ := strconv.Atoi(w)
			q.Week = n
		}
	}
	if wd, ok := pf.values["weekday"]; ok {
		if !oneTwoDigits.MatchString(wd) {
			return core.NewFailure(core.ErrUsage)
		}
		q.Weekday, _ = strconv.Atoi(wd)
	}
	if pf.bools["today"] {
		q.Date = "today"
	} else if pf.bools["tomorrow"] {
		q.Date = "tomorrow"
	} else {
		q.Date = pf.values["date"]
	}

	if pf.bools["export-ics"] {
		if pf.bools["free"] || pf.bools["periods"] || dateCount > 0 || pf.values["weekday"] != "" {
			return core.NewFailure(core.ErrUsage)
		}
		data, text, err := client.ExportTimetableCalendar(ctx, teaching.TimetableCalendarQuery{Semester: q.Semester, Week: q.Week, Graduate: q.Graduate, ConfirmSave: true})
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	}
	if pf.bools["periods"] {
		if len(pf.values) != 0 || dateCount > 0 || pf.bools["free"] {
			return core.NewFailure(core.ErrUsage)
		}
		data, text := jwc.ClassTimes()
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	}
	if pf.bools["free"] {
		if q.Week != nil || pf.values["weekday"] != "" {
			return core.NewFailure(core.ErrUsage)
		}
		data, text, err := client.FreePeriods(ctx, teaching.FreePeriodsQuery{Date: q.Date, Semester: q.Semester, Graduate: q.Graduate})
		if err != nil {
			return err
		}
		return writeOut(streams.Stdout, pf.bools["json"], data, text)
	}
	data, err := client.FetchTimetable(ctx, q)
	if err != nil {
		return err
	}
	return writeOut(streams.Stdout, pf.bools["json"], data, teaching.FormatTimetable(data))
}
