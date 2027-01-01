package dining

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/campuslife"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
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
	wanted, filter, err := campuslife.Filter(q.Campus, q.Query)
	if err != nil {
		return nil, "", err
	}
	filter = strings.ReplaceAll(filter, "食堂", "餐厅")
	body, err := campuslife.Get(ctx, c.Public, "jczs/main")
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
		name, campus := shared.CleanField(row.Name), shared.CleanField(row.Campus)
		if row.ID <= 0 || row.ID > 999999999 || seen[row.ID] || campus == "" || name == "" || row.Open == nil || *row.Open < 0 || *row.Open > 1 {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		seen[row.ID] = true
		if (wanted == "" || strings.TrimSuffix(campus, "校区") == wanted) && strings.Contains(shared.NormalizeSearch(name), filter) {
			out.Items = append(out.Items, Canteen{ID: row.ID, Campus: campus, Name: name, Paused: *row.Open == 0, Note: shared.CleanField(row.Note), URL: campuslife.Site + "/ui/restaurant?id=" + strconv.Itoa(row.ID)})
		}
	}
	return out, shared.FormatRows(out.Items, nil, Canteen.text) + "\n" + out.Note, nil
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

type DiningCompareQuery struct {
	IDs []int `json:"ids" jsonschema:"从 list_sjtu_canteens 选取 2 至 4 个不同的餐厅编号，按输入顺序展示。注意核对校区。"`
}

type DiningChoice struct {
	CanteenID int     `json:"canteenId"`
	Area      string  `json:"area"`
	Index     float64 `json:"diningIndex"`
	AsOf      string  `json:"asOf"`
}

type DiningComparison struct {
	Items       []*DiningResult `json:"items"`
	Unavailable []Canteen       `json:"unavailable"`
	Lowest      []DiningChoice  `json:"lowestIndexAreas,omitempty"`
	WithIndex   int             `json:"canteensWithIndex"`
	Note        string          `json:"note"`
}

func (c *Client) diningSelection(ctx context.Context, ids []int) ([]Canteen, error) {
	for i, id := range ids {
		if id <= 0 || id > 999999999 || slices.Contains(ids[:i], id) {
			return nil, core.NewFailure(core.ErrUsage)
		}
	}
	if ctx.Err() != nil {
		return nil, core.NewFailure(core.ErrInterrupted)
	}
	list, _, err := c.ListCanteens(ctx, CanteensQuery{})
	if err != nil {
		return nil, err
	}
	selected := make([]Canteen, len(ids))
	for i, id := range ids {
		for _, it := range list.Items {
			if it.ID == id {
				selected[i] = it
				break
			}
		}
		if selected[i].ID == 0 {
			return nil, core.NewFailure(core.ErrNotFound)
		}
	}
	return selected, nil
}

func (c *Client) diningBody(ctx context.Context, id int) ([]byte, error) {
	return campuslife.Get(ctx, c.Public, "jczs/sub?id="+strconv.Itoa(id))
}

func (c *Client) DiningIndex(ctx context.Context, q CanteenQuery) (*DiningResult, string, error) {
	selected, err := c.diningSelection(ctx, []int{q.ID})
	if err != nil {
		return nil, "", err
	}
	body, err := c.diningBody(ctx, q.ID)
	if err != nil {
		return nil, "", err
	}
	data, err := parseDiningIndex(selected[0], body, c.Time().In(shared.Shanghai))
	if err != nil {
		return nil, "", err
	}
	return data, data.text() + "\n" + data.Note, nil
}

func (c *Client) CompareDiningIndices(ctx context.Context, q DiningCompareQuery) (*DiningComparison, string, error) {
	if len(q.IDs) < 2 || len(q.IDs) > 4 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	selected, err := c.diningSelection(ctx, q.IDs)
	if err != nil {
		return nil, "", err
	}
	if ctx.Err() != nil {
		return nil, "", core.NewFailure(core.ErrInterrupted)
	}
	// Fetch at most four details after checking every id. Apply the same time
	// cutoff after the last reply, even when one canteen is slow.
	bodies := make([][]byte, len(selected))
	failures := make([]error, len(selected))
	var wg sync.WaitGroup
	for i, it := range selected {
		wg.Go(func() { bodies[i], failures[i] = c.diningBody(ctx, it.ID) })
	}
	wg.Wait()
	if ctx.Err() != nil {
		return nil, "", core.NewFailure(core.ErrInterrupted)
	}
	now := c.Time().In(shared.Shanghai)
	out := &DiningComparison{Unavailable: []Canteen{}}
	var lines []string
	for i, it := range selected {
		var data *DiningResult
		if failures[i] == nil {
			data, failures[i] = parseDiningIndex(it, bodies[i], now)
		}
		if failures[i] != nil {
			out.Unavailable = append(out.Unavailable, it)
			lines = append(lines, it.text()+"\n分区信息读取失败，无法比较。")
			continue
		}
		for _, area := range data.Items {
			if area.Index != nil {
				out.WithIndex++
				break
			}
		}
		out.Items = append(out.Items, data)
		lines = append(lines, data.text())
	}
	if len(out.Items) == 0 {
		return nil, "", failures[0]
	}
	out.Note = fmt.Sprintf("所选 %d 家餐厅中，%d 家有当前分区指数，%d 家读取失败。按输入顺序展示，请对照餐次和统计时间，缺数据不等于零。", len(selected), out.WithIndex, len(out.Unavailable))
	if out.WithIndex < 2 {
		out.Note += "当前数据不足以比较两家餐厅。"
	}
	if out.WithIndex >= 2 {
		out.Lowest = lowestDiningAreas(out.Items)
		lines = append(lines, "有数据的分区中，就餐指数最低："+shared.FormatRows(out.Lowest, nil, func(it DiningChoice) string {
			return fmt.Sprintf("[%d] %s  %.2f  统计于 %s", it.CanteenID, it.Area, it.Index, it.AsOf)
		}))
	}
	out.Note += diningIndexNote
	return out, out.Note + "\n\n" + strings.Join(lines, "\n\n"), nil
}

func lowestDiningAreas(items []*DiningResult) []DiningChoice {
	var best []DiningChoice
	for _, item := range items {
		for _, area := range item.Items {
			if area.Index == nil || len(best) > 0 && *area.Index > best[0].Index {
				continue
			}
			if len(best) > 0 && *area.Index < best[0].Index {
				best = best[:0]
			}
			best = append(best, DiningChoice{CanteenID: item.Canteen.ID, Area: area.Name, Index: *area.Index, AsOf: area.AsOf})
		}
	}
	return best
}

const diningIndexNote = "餐次来自校方配置。仅显示本时段 10 分钟内的就餐指数，指数不能换算为空座数。"

func parseDiningIndex(canteen Canteen, body []byte, now time.Time) (*DiningResult, error) {
	out := &DiningResult{Canteen: canteen, Items: []DiningArea{}, Note: diningIndexNote}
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
		return nil, core.NewFailure(core.ErrResponse)
	}
	data := response.Data
	out.CheckedAt = now.Format(time.RFC3339)
	out.Period = shared.CleanField(data.Schedule)
	mealNames := map[string]string{"1": "早餐", "2": "午餐", "3": "晚餐"}
	if out.Period == "" && *data.Status != 0 {
		out.Period = mealNames[strconv.Itoa(data.Meal)]
	}
	if out.Period == "" {
		out.Period = "未标注时段"
	}
	for _, r := range data.Areas {
		it := DiningArea{Name: shared.CleanField(r.Name), Meals: []string{}, Note: shared.CleanField(r.Note)}
		if it.Name == "" || r.Open == nil || *r.Open < 0 || *r.Open > 1 {
			return nil, core.NewFailure(core.ErrResponse)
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
			if desc := shared.CleanField(r.Closure); *r.Open == 0 && desc != "" {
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
				stamp, err := time.ParseInLocation(time.DateTime, sample.Time, shared.Shanghai)
				if err != nil || sample.Rate == nil || *sample.Rate < 0 {
					return nil, core.NewFailure(core.ErrResponse)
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
	return out, nil
}

func (out *DiningResult) text() string {
	text := shared.FormatRows(out.Items, nil, func(it DiningArea) string {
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
	return out.Canteen.text() + "\n查询时间 " + out.CheckedAt + "  " + out.Period + "\n" + text
}

const diningGuideSite = "https://houqin.sjtu.edu.cn/web/fwdh/cysy"

type DiningGuideQuery struct {
	Campus string `json:"campus,omitempty" jsonschema:"后勤指南的校区名，如闵行或徐汇。留空查所有已列校区。"`
	Query  string `json:"query,omitempty" jsonschema:"本机按餐厅名、档口或供餐时段的原文筛选。空格分隔的词需出现在同一餐厅，可用独立的楼层词限定一层，如 二餐 二楼 陈香贵。"`
}

type DiningGuideEntry struct {
	Campus string   `json:"campus"`
	Name   string   `json:"name"`
	Lines  []string `json:"lines"`
}

type DiningGuide struct {
	Published string             `json:"published"`
	URL       string             `json:"url"`
	Note      string             `json:"note"`
	Items     []DiningGuideEntry `json:"items"`
}

var (
	diningCampus    = regexp.MustCompile(`^[一二三四五六七八九十]+、 *([^ 、:：]+)校区[:：]?$`)
	diningBuilding  = regexp.MustCompile(`^[（(][一二三四五六七八九十]+[）)] *(.*)$`)
	diningNumber    = regexp.MustCompile(`^第([一二三四五六七八九十]+)(?:餐饮大楼|食堂|餐厅)$`)
	diningFloorTerm = regexp.MustCompile(`^([1-9一二三四五六七八九])(?:楼|层|f)$`)
	diningFloorLine = regexp.MustCompile(`^([1-9]f) *:`)
)

// The guide alternates building hours, floor labels and individual counter hours.
// Keep them together in source order, without assigning general hours to every counter.
func parseDiningGuide(content string) ([]DiningGuideEntry, error) {
	bad := core.NewFailure(core.ErrResponse)
	text := shared.PlainTextHTML(content, 20000)
	var entries []DiningGuideEntry
	campus := ""
	var current *DiningGuideEntry
	for raw := range strings.SplitSeq(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if m := diningCampus.FindStringSubmatch(line); m != nil {
			if campus != "" {
				return nil, bad
			}
			campus = m[1]
			continue
		}
		if strings.HasPrefix(line, "校园卡充值服务时间") {
			if current == nil {
				return nil, bad
			}
			current = nil
			campus = ""
			continue
		}
		if m := diningBuilding.FindStringSubmatch(line); m != nil {
			name := strings.TrimRight(m[1], " ：:")
			if campus == "" || name == "" {
				return nil, bad
			}
			entries = append(entries, DiningGuideEntry{Campus: campus, Name: name})
			current = &entries[len(entries)-1]
			continue
		}
		if campus == "" {
			continue
		}
		if current == nil || strings.Contains(line, "充值") || strings.Contains(line, "投诉电话") {
			return nil, bad
		}
		current.Lines = append(current.Lines, line)
	}
	if campus != "" || len(entries) == 0 || len(entries) > 100 {
		return nil, bad
	}
	for _, entry := range entries {
		if len(entry.Lines) == 0 {
			return nil, bad
		}
	}
	return entries, nil
}

func (c *Client) SearchDiningGuide(ctx context.Context, q DiningGuideQuery) (*DiningGuide, string, error) {
	campus, filter, err := campuslife.Filter(q.Campus, q.Query)
	if err != nil {
		return nil, "", err
	}
	body, err := c.PostForm(ctx, diningGuideSite, url.Values{})
	if err != nil {
		return nil, "", err
	}
	var r struct {
		Code int `json:"code"`
		Data struct {
			Type    string `json:"newsType"`
			Title   string `json:"newsTitle"`
			Date    string `json:"releaseDate"`
			Content string `json:"newsContent"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &r) != nil || r.Code != 200 || r.Data.Type != "cysy" || strings.TrimSpace(r.Data.Title) != "就餐指南" {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	if _, err := time.Parse(time.DateOnly, r.Data.Date); err != nil {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	entries, err := parseDiningGuide(r.Data.Content)
	if err != nil {
		return nil, "", err
	}
	out := &DiningGuide{Published: r.Data.Date, URL: diningGuideSite, Note: "后勤指南按餐厅列出楼层、档口和常规时段。档口时间可能与整楼不同。商家和假期安排可能变化，当前营业情况请核对后勤通知或现场。", Items: []DiningGuideEntry{}}
	terms := strings.Fields(strings.ReplaceAll(filter, "中餐", "午餐"))
	floor := ""
	for i, term := range terms {
		if m := diningFloorTerm.FindStringSubmatch(term); m != nil {
			floor = m[1] + "f"
			if n := slices.Index([]string{"一", "二", "三", "四", "五", "六", "七", "八", "九"}, m[1]); n >= 0 {
				floor = strconv.Itoa(n+1) + "f"
			}
			terms[i] = floor
		}
	}
	if floor != "" {
		out.Note += "已限定楼层，同时保留楼层标记前的整楼说明。"
	}
buildings:
	for _, entry := range entries {
		if campus != "" && campus != entry.Campus {
			continue
		}
		if floor != "" {
			var selected []string
			level := ""
			found := false
			for _, line := range entry.Lines {
				if m := diningFloorLine.FindStringSubmatch(shared.NormalizeSearch(line)); m != nil {
					level = m[1]
					found = found || level == floor
				}
				if level == "" || level == floor {
					selected = append(selected, line)
				}
			}
			if !found {
				continue
			}
			entry.Lines = selected
		}
		haystack := entry.Campus + "校区 " + entry.Name + " " + strings.Join(entry.Lines, " ")
		if m := diningNumber.FindStringSubmatch(entry.Name); m != nil {
			haystack += " " + m[1] + "餐 第" + m[1] + "食堂 第" + m[1] + "餐厅"
		}
		haystack = strings.ReplaceAll(shared.NormalizeSearch(haystack), "中餐", "午餐")
		for _, term := range terms {
			if !strings.Contains(haystack, term) {
				continue buildings
			}
		}
		out.Items = append(out.Items, entry)
	}
	text := shared.FormatRows(out.Items, nil, func(it DiningGuideEntry) string {
		return it.Campus + "校区  " + it.Name + "\n  " + strings.Join(it.Lines, "\n  ")
	})
	return out, "后勤就餐指南  发布于 " + out.Published + "\n" + out.Note + "\n" + text + "\n" + out.URL, nil
}
