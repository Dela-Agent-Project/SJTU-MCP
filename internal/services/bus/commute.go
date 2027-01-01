package bus

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/campuslife"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

type CommuteQuery struct {
	From string `json:"from" jsonschema:"出发校区，徐汇或闵行，查前往另一校区的通勤班车。"`
}

type CommuteDeparture struct {
	Time       string `json:"time"`
	NeedsCheck bool   `json:"needsCheck"`
}

type CommuteSchedule struct {
	Name       string             `json:"name"`
	Departures []CommuteDeparture `json:"departures"`
}

type CommuteTimetable struct {
	From              string            `json:"from"`
	To                string            `json:"to"`
	Schedules         []CommuteSchedule `json:"schedules"`
	ReferenceDate     string            `json:"referenceDate,omitempty"`
	ReferenceSchedule string            `json:"referenceSchedule,omitempty"`
	Note              string            `json:"note"`
	URL               string            `json:"url"`
	GuideURL          string            `json:"guideUrl"`
}

func (c *Client) CommuteTimetable(ctx context.Context, q CommuteQuery) (*CommuteTimetable, string, error) {
	from := strings.TrimSuffix(strings.TrimSpace(q.From), "校区")
	var id, to string
	switch from {
	case "徐汇":
		id, to = "1", "闵行"
	case "闵行":
		id, to = "2", "徐汇"
	default:
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	body, err := campuslife.Get(ctx, c.Public, "v1/commute/timetable/"+id)
	if err != nil {
		return nil, "", err
	}
	var response struct {
		Success bool `json:"success"`
		Code    int  `json:"code"`
		Data    struct {
			From  string `json:"from"`
			To    string `json:"to"`
			Lines []struct {
				From      string `json:"from"`
				To        string `json:"to"`
				Schedules []struct {
					Name       string `json:"name"`
					Departures []struct {
						Time  string `json:"time"`
						Count *int   `json:"count"`
					} `json:"departures"`
				} `json:"schedules"`
			} `json:"lines"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &response) != nil || !response.Success || response.Code != 0 || response.Data.From != from || response.Data.To != to || len(response.Data.Lines) == 0 {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	// The public timetable renders the first line only. Other records include
	// residential stops with their own calendars and boarding arrangements.
	line := response.Data.Lines[0]
	if line.From != from+"校区" || line.To != to+"校区" || len(line.Schedules) == 0 || len(line.Schedules) > 12 {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	out := &CommuteTimetable{
		From: line.From, To: line.To, URL: campuslife.Site + "/ui/commuting?id=" + id, GuideURL: shuttleGuideSite,
		Note: "常规计划表。标注需核对的时刻在交大生活中列出，但来源的 count 为零或缺失。考试周调时、春节停驶和学生预约要求请查后勤指南，乘车前核对临时通知。",
	}
	var rows []string
	for _, group := range line.Schedules {
		s := CommuteSchedule{Name: shared.CleanField(group.Name), Departures: []CommuteDeparture{}}
		if s.Name == "" || len(s.Name) > 160 || len(group.Departures) > 150 {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		var times []string
		for _, d := range group.Departures {
			if _, err := time.Parse("15:04", d.Time); err != nil || len(d.Time) != 5 || d.Count != nil && *d.Count < 0 {
				return nil, "", core.NewFailure(core.ErrResponse)
			}
			dep := CommuteDeparture{Time: d.Time, NeedsCheck: d.Count == nil || *d.Count == 0}
			s.Departures = append(s.Departures, dep)
			label := dep.Time
			if dep.NeedsCheck {
				label += "（需核对）"
			}
			times = append(times, label)
		}
		if len(times) == 0 {
			times = append(times, "未列班次")
		}
		rows = append(rows, s.Name+"  "+strings.Join(times, "  "))
		out.Schedules = append(out.Schedules, s)
	}
	out.ReferenceDate, out.ReferenceSchedule = c.commuteStage(ctx, out.Schedules)
	if ctx.Err() != nil {
		return nil, "", core.NewFailure(core.ErrInterrupted)
	}
	ref := "未能确认今日参考表，请核对日期。"
	if out.ReferenceDate != "" {
		ref = out.ReferenceDate + "  交大生活参考表  " + out.ReferenceSchedule
	}
	return out, fmt.Sprintf("%s → %s\n%s\n%s\n%s\n%s\n%s", out.From, out.To, ref, strings.Join(rows, "\n"), out.Note, out.URL, out.GuideURL), nil
}

// Campus Life maps curStage.type to schedule names, not schedule IDs. Leave
// the reference unset on a stale date, a failed lookup or an ambiguous match.
func (c *Client) commuteStage(ctx context.Context, schedules []CommuteSchedule) (string, string) {
	body, err := campuslife.Get(ctx, c.Public, "v1/curStage")
	var stage struct {
		Success bool `json:"success"`
		Code    int  `json:"code"`
		Data    struct {
			Date string `json:"date"`
			Type int    `json:"type"`
		} `json:"data"`
	}
	if err != nil || json.Unmarshal(body, &stage) != nil || !stage.Success || stage.Code != 0 || stage.Data.Date != c.Time().In(shared.Shanghai).Format(time.DateOnly) {
		return "", ""
	}
	var key, match string
	switch stage.Data.Type {
	case 1:
		key = "学期中"
	case 2, 3:
		key = "节假"
	case 4, 5:
		key = "寒暑假"
	default:
		return "", ""
	}
	for _, s := range schedules {
		if strings.Contains(s.Name, key) {
			if match != "" {
				return "", ""
			}
			match = s.Name
		}
	}
	if match == "" {
		return "", ""
	}
	return stage.Data.Date, match
}
