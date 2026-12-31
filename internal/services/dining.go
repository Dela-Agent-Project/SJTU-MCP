package services

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

type CanteensQuery struct {
	Campus string `json:"campus,omitempty" jsonschema:"校区名，例如闵行、徐汇、张江。省略列出所有校区。"`
	Query  string `json:"query,omitempty" jsonschema:"在本地按餐厅名查找，如二餐、哈乐。"`
}

type CanteenQuery struct {
	ID int `json:"id" jsonschema:"list_sjtu_canteens 返回的餐厅 id，注意同名餐厅所在的校区。"`
}

type Canteen struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	Campus string `json:"campus"`
	Paused bool   `json:"suspended"`
	Note   string `json:"note,omitempty"`
	URL    string `json:"url"`
}

type CanteensResult struct {
	Items []Canteen `json:"items"`
	Note  string    `json:"note"`
}

type DiningArea struct {
	Name   string   `json:"name"`
	Meals  []string `json:"meals"`
	Note   string   `json:"note,omitempty"`
	Status string   `json:"status"`
	AsOf   string   `json:"asOf,omitempty"`
	Index  *float64 `json:"diningIndex,omitempty"`
}

type DiningResult struct {
	Canteen   Canteen      `json:"canteen"`
	CheckedAt string       `json:"checkedAt"`
	Period    string       `json:"period"`
	Note      string       `json:"note"`
	Items     []DiningArea `json:"items"`
}

func (c *Client) ListCanteens(ctx context.Context, q CanteensQuery) (*CanteensResult, string, error) {
	var err error
	if q.Campus != "" {
		q.Campus, err = ValidateKeyword(strings.TrimSuffix(strings.TrimSpace(q.Campus), "校区"))
		if err != nil {
			return nil, "", err
		}
	}
	if q.Query != "" {
		q.Query, err = ValidateKeyword(q.Query)
		if err != nil {
			return nil, "", err
		}
	}
	filter := NormalizeSearch(strings.ReplaceAll(q.Query, "食堂", "餐厅"))
	body, err := c.publicRequest(ctx, campusLife+"/api/jczs/main", nil)
	if err != nil {
		return nil, "", err
	}
	var response struct {
		Code *int `json:"code"`
		Data []struct {
			ID     int    `json:"id"`
			Campus string `json:"campus"`
			Name   string `json:"name"`
			Open   *int   `json:"isOpen"`
			Note   string `json:"note"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &response) != nil || response.Code == nil || *response.Code != 0 || response.Data == nil || len(response.Data) > 100 {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	out := &CanteensResult{Items: []Canteen{}, Note: "仅列交大生活就餐指数覆盖的餐厅。未标暂停不代表此刻供餐，请按编号查看分区与就餐时段。"}
	seen := map[int]bool{}
	for _, row := range response.Data {
		name, campus := CleanField(row.Name), CleanField(row.Campus)
		if row.ID <= 0 || row.ID > 999999999 || seen[row.ID] || campus == "" || name == "" || row.Open == nil || *row.Open < 0 || *row.Open > 1 {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		seen[row.ID] = true
		if (q.Campus == "" || strings.TrimSuffix(campus, "校区") == q.Campus) && strings.Contains(NormalizeSearch(name), filter) {
			out.Items = append(out.Items, Canteen{ID: row.ID, Campus: campus, Name: name, Paused: *row.Open == 0, Note: CleanField(row.Note), URL: campusLife + "/ui/restaurant?id=" + strconv.Itoa(row.ID)})
		}
	}
	return out, FormatRows(out.Items, nil, Canteen.text) + "\n" + out.Note, nil
}

func (r Canteen) text() string {
	line := fmt.Sprintf("[%d] %s · %s", r.ID, r.Campus, r.Name)
	if r.Paused {
		line += "  暂停营业"
	}
	if r.Note != "" {
		line += "  " + r.Note
	}
	return line + "\n" + r.URL
}

func (c *Client) DiningIndex(ctx context.Context, q CanteenQuery) (*DiningResult, string, error) {
	if q.ID <= 0 || q.ID > 999999999 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	list, _, err := c.ListCanteens(ctx, CanteensQuery{})
	if err != nil {
		return nil, "", err
	}
	out := &DiningResult{Items: []DiningArea{}, Note: "餐次来自校方配置。仅显示本时段 10 分钟内的就餐指数，指数不能换算为空座数。"}
	for _, it := range list.Items {
		if it.ID == q.ID {
			out.Canteen = it
			break
		}
	}
	if out.Canteen.ID == 0 {
		return nil, "", core.NewFailure(core.ErrNotFound)
	}
	body, err := c.publicRequest(ctx, campusLife+"/api/jczs/sub?id="+strconv.Itoa(q.ID), nil)
	if err != nil {
		return nil, "", err
	}
	var response struct {
		Code *int `json:"code"`
		Data struct {
			Schedule string `json:"scheduleDesc"`
			Status   *int   `json:"scheduleStatus"`
			Meal     int    `json:"scheduleBldId"`
			Areas    []struct {
				Name    string `json:"name"`
				Open    *int   `json:"isOpen"`
				MealIDs string `json:"bldIds"`
				Closure string `json:"closeDesc"`
				Note    string `json:"note"`
				Current []struct {
					Time string   `json:"time"`
					Rate *float64 `json:"rate"`
				} `json:"curRates"`
			} `json:"subs"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &response) != nil || response.Code == nil || *response.Code != 0 || response.Data.Status == nil ||
		response.Data.Areas == nil || len(response.Data.Areas) > 100 {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	data := response.Data
	now := c.now().In(shanghaiLoc)
	out.CheckedAt = now.Format(time.RFC3339)
	out.Period = CleanField(data.Schedule)
	mealNames := map[string]string{"1": "早餐", "2": "午餐", "3": "晚餐"}
	if out.Period == "" && *data.Status != 0 {
		out.Period = mealNames[strconv.Itoa(data.Meal)]
	}
	if out.Period == "" {
		out.Period = "未标注时段"
	}
	for _, r := range data.Areas {
		it := DiningArea{Name: CleanField(r.Name), Meals: []string{}, Note: CleanField(r.Note)}
		if it.Name == "" || r.Open == nil || *r.Open < 0 || *r.Open > 1 {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		serves := false
		for id := range strings.SplitSeq(r.MealIDs, ",") {
			if name := mealNames[id]; name != "" {
				it.Meals = append(it.Meals, name)
				if id == strconv.Itoa(data.Meal) {
					serves = true
				}
			}
		}
		switch {
		case out.Canteen.Paused || *r.Open == 0:
			it.Status = "暂停营业"
			if desc := CleanField(r.Closure); *r.Open == 0 && desc != "" {
				it.Status = desc
			}
		case *data.Status == 0:
			it.Status = "非开放时段"
		case !serves:
			it.Status = "未列入当前餐次"
		case len(r.Current) == 0:
			it.Status = "暂无当前指数"
		default:
			// Only curRates belongs to the current day. Never substitute ydaRates.
			var latest time.Time
			for _, sample := range r.Current {
				stamp, err := time.ParseInLocation(time.DateTime, sample.Time, shanghaiLoc)
				if err != nil || sample.Rate == nil || *sample.Rate < 0 {
					return nil, "", core.NewFailure(core.ErrResponse)
				}
				if stamp.After(latest) {
					latest = stamp
					it.Index = sample.Rate
				}
			}
			it.AsOf = latest.Format(time.RFC3339)
			it.Status = "就餐指数"
			if latest.After(now) || now.Sub(latest) > 10*time.Minute || latest.Format(time.DateOnly) != now.Format(time.DateOnly) {
				it.Status = "统计时间异常或已过期，未显示指数"
				it.Index = nil
			}
		}
		out.Items = append(out.Items, it)
	}
	text := FormatRows(out.Items, nil, func(it DiningArea) string {
		line := it.Name + "  " + strings.Join(it.Meals, "、") + "  " + it.Status
		if it.Index != nil {
			line += fmt.Sprintf(" %.2f", *it.Index)
		}
		if it.AsOf != "" {
			line += "  统计于 " + it.AsOf
		}
		if it.Note != "" {
			line += "  " + it.Note
		}
		return line
	})
	return out, out.Canteen.text() + "\n查询时间 " + out.CheckedAt + "  " + out.Period + "\n" + text + "\n" + out.Note, nil
}
