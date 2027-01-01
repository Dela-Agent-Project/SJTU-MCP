package gates

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/campuslife"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

type GatesQuery struct {
	Campus string `json:"campus,omitempty" jsonschema:"按校区全名筛选，如闵行、徐汇、七宝、张江、北校区。"`
	Query  string `json:"query,omitempty" jsonschema:"在本机按门名、别名或地址筛选，如南大门、校医院、东川路。"`
}

type CampusGate struct {
	Campus    string `json:"campus"`
	Name      string `json:"name"`
	Address   string `json:"address,omitempty"`
	Closed    bool   `json:"closed"`
	Closure   string `json:"closureReason,omitempty"`
	WalkHours string `json:"pedestrianAndBicycleHours,omitempty"`
	CarHours  string `json:"motorVehicleHours,omitempty"`
	CarPolicy string `json:"motorVehiclePolicy,omitempty"`
	Note      string `json:"note,omitempty"`
}

type GatesResult struct {
	URL   string       `json:"url"`
	Note  string       `json:"note"`
	Items []CampusGate `json:"items"`
}

func (c *Client) ListGates(ctx context.Context, q GatesQuery) (*GatesResult, string, error) {
	campus, filter, err := campuslife.Filter(q.Campus, q.Query)
	if err != nil {
		return nil, "", err
	}
	body, err := campuslife.Get(ctx, c.Public, "schoolGateTraffic")
	if err != nil {
		return nil, "", err
	}
	var response struct {
		Code *int `json:"code"`
		Data []struct {
			Campus    string `json:"campus"`
			Name      string `json:"gate"`
			Address   string `json:"address"`
			Open      *int   `json:"isOpen"`
			Closure   string `json:"closeDesc"`
			Walk      *int   `json:"canNmv"`
			Car       *int   `json:"canMv"`
			WalkHours string `json:"nmvTrafficPeriod"`
			CarHours  string `json:"mvTrafficPeriod"`
			Note      string `json:"note"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &response) != nil || response.Code == nil || *response.Code != 0 || response.Data == nil || len(response.Data) > 150 {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	out := &GatesResult{URL: campuslife.Site + "/ui/gate", Note: "交大生活公布的校门安排。未标关闭仍须核对时段、方向和入校资格，临时调整以学校通知及现场为准。", Items: []CampusGate{}}
	for _, row := range response.Data {
		it := CampusGate{Campus: shared.CleanField(row.Campus), Name: shared.CleanField(row.Name), Address: shared.CleanField(row.Address)}
		if it.Name == "" || it.Campus == "" || row.Open == nil || (*row.Open != 0 && *row.Open != 1) {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		if campus != "" && strings.TrimSuffix(it.Campus, "校区") != campus || !strings.Contains(shared.NormalizeSearch(it.Name+" "+it.Address), filter) {
			continue
		}
		if *row.Open == 0 {
			// A closed gate can still carry an old timetable and permission flags.
			it.Closed = true
			it.Closure = shared.CleanField(row.Closure)
		} else {
			if row.Walk == nil || row.Car == nil || *row.Walk < 0 || *row.Walk > 1 || *row.Car < 0 || *row.Car > 2 {
				return nil, "", core.NewFailure(core.ErrResponse)
			}
			if *row.Walk == 1 {
				it.WalkHours = gatePeriods(row.WalkHours)
			} else {
				it.WalkHours = "不可通行"
			}
			switch *row.Car {
			case 0:
				it.CarPolicy = "禁止通行"
			case 1:
				it.CarPolicy = "按时段通行"
			case 2:
				it.CarPolicy = "限行，请核对车辆资格"
			}
			if *row.Car != 0 {
				it.CarHours = gatePeriods(row.CarHours)
			}
			it.Note = shared.CleanField(row.Note)
		}
		out.Items = append(out.Items, it)
	}
	text := shared.FormatRows(out.Items, nil, func(it CampusGate) string {
		line := strings.TrimSpace(fmt.Sprintf("%s · %s  %s", it.Campus, it.Name, it.Address))
		if it.Closed {
			if it.Closure != "" && it.Closure != "关闭" {
				return line + "  关闭（" + it.Closure + "）"
			}
			return line + "  关闭"
		}
		line += "\n行人与非机动车  " + it.WalkHours + "\n机动车  " + it.CarPolicy
		if it.CarHours != "" {
			line += "  " + it.CarHours
		}
		if it.Note != "" {
			line += "\n注意  " + it.Note
		}
		return line
	})
	return out, text + "\n" + out.Note + "\n" + out.URL, nil
}

func gatePeriods(raw string) string {
	if s := shared.CleanField(raw); s != "" {
		return strings.ReplaceAll(s, "^", "、")
	}
	return "未标注时段"
}
