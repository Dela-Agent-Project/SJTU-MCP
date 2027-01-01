package bus

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/campuslife"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

const busPath = "v1/shuttle/918484/"
const shuttleGuideSite = "https://houqin.sjtu.edu.cn/web/fwdh/jtzn"

var shuttleImage = regexp.MustCompile(`^/web/static/images/user//?[0-9]+/[0-9]{8}/[0-9]+\.(jpg|jpeg|png)$`)

type BusStopsQuery struct {
	Direction string `json:"direction,omitempty" jsonschema:"顺时针或逆时针，省略返回双向站序。"`
	Query     string `json:"query,omitempty" jsonschema:"按站名筛选，如图书馆。省略返回沿线各站。"`
}

type BusStop struct {
	Direction string `json:"direction"`
	Index     int    `json:"index"`
	ID        int    `json:"id"`
	Name      string `json:"name"`
}

type BusStopsResult struct {
	URL   string    `json:"url"`
	Items []BusStop `json:"items"`
}

type BusTimetableQuery struct {
	Direction string `json:"direction" jsonschema:"list_sjtu_bus_stops 返回的方向，顺时针或逆时针。"`
	ID        int    `json:"id" jsonschema:"list_sjtu_bus_stops 返回的方向对应站点 id，留意起点与终点可能同名。"`
}

type BusTime struct {
	Date  string `json:"executionDate"`
	Time  string `json:"time"`
	Kind  string `json:"type"`
	Label string `json:"label,omitempty"`
}

type BusTimetable struct {
	URL       string    `json:"url"`
	Stop      BusStop   `json:"stop"`
	CheckedAt string    `json:"checkedAt"`
	HasToday  bool      `json:"hasToday"`
	Next      *BusTime  `json:"next,omitempty"`
	Note      string    `json:"note"`
	Items     []BusTime `json:"items"`
}

// Index is the stop order. Timetables use the outer id for this direction.
// The nested station.id can differ at the same place or repeat at both ends.
func (c *Client) BusStops(ctx context.Context, q BusStopsQuery) (*BusStopsResult, string, error) {
	directions := []string{"顺时针", "逆时针"}
	if q.Direction != "" {
		if !slices.Contains(directions, q.Direction) {
			return nil, "", core.NewFailure(core.ErrUsage)
		}
		directions = []string{q.Direction}
	}
	filter := ""
	if q.Query != "" {
		keyword, err := shared.ValidateKeyword(q.Query)
		if err != nil {
			return nil, "", err
		}
		filter = shared.NormalizeSearch(keyword)
	}
	out := &BusStopsResult{URL: shared.CampusMap, Items: []BusStop{}}
	for _, direction := range directions {
		body, err := campuslife.Get(ctx, c.Public, busURL(direction)+"stations")
		if err != nil {
			return nil, "", err
		}
		var response struct {
			Success bool `json:"success"`
			Data    []struct {
				ID      int `json:"id"`
				Index   int `json:"index"`
				Station struct {
					Name string `json:"name"`
				} `json:"station"`
			} `json:"data"`
		}
		if json.Unmarshal(body, &response) != nil || !response.Success || response.Data == nil || len(response.Data) > 150 {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		seen := map[int]bool{}
		for i, row := range response.Data {
			name := shared.CleanField(row.Station.Name)
			if name == "" || row.Index != i+1 || row.ID < 1 || row.ID > 999999999 || seen[row.ID] {
				return nil, "", core.NewFailure(core.ErrResponse)
			}
			seen[row.ID] = true
			if strings.Contains(shared.NormalizeSearch(name), filter) {
				out.Items = append(out.Items, BusStop{Direction: direction, Index: row.Index, ID: row.ID, Name: name})
			}
		}
	}
	text := shared.FormatRows(out.Items, nil, BusStop.text)
	return out, text + "\n" + out.URL, nil
}

func busURL(direction string) string {
	if direction == "顺时针" {
		return busPath + "0/"
	}
	return busPath + "1/"
}

func (s BusStop) text() string {
	return fmt.Sprintf("%s 第 %d 站  %s  [id=%d]", s.Direction, s.Index, s.Name, s.ID)
}

type BusRouteQuery struct {
	From string `json:"from" jsonschema:"闵行校内上车站名或唯一片段，例如包玉刚、四餐、菁菁堂。"`
	To   string `json:"to" jsonschema:"闵行校内下车站名或唯一片段，例如学生服务中心。不含地铁站短驳。"`
}

type BusRoute struct {
	Direction string    `json:"direction"`
	StopCount int       `json:"stopCount"`
	Stops     []BusStop `json:"stops"`
}

type BusRoutesResult struct {
	Items []BusRoute `json:"items"`
	Note  string     `json:"note"`
	URL   string     `json:"url"`
}

// A matching name on both lines is one choice. The two boarding platforms
// and the terminal all refer to Jingjing Square, but keep their actual ids.
func busRoutePositions(lines [2][]BusStop, query string, boarding bool) ([2]int, string, error) {
	positions := [2]int{-1, -1}
	var name string
	for i, line := range lines {
		for j, stop := range line {
			if boarding && j == len(line)-1 || !boarding && j == 0 {
				continue
			}
			label := shared.NormalizeSearch(stop.Name)
			if !strings.Contains(label, query) {
				continue
			}
			if j == 0 || j == len(line)-1 {
				label = "菁菁堂广场"
			}
			if positions[i] >= 0 || name != "" && label != name {
				return positions, "", &core.Failure{Code: core.ErrUsage, Message: "站名匹配到多站。请用 list_sjtu_bus_stops 或 sjtu-mcp bus stops 查看完整站名。"}
			}
			positions[i] = j
			name = label
		}
	}
	if name == "" {
		return positions, "", &core.Failure{Code: core.ErrNotFound, Message: "未匹配到校内上车站或下车站。地铁站短驳请另查。用 list_sjtu_bus_stops 或 sjtu-mcp bus stops 核对站名。"}
	}
	return positions, name, nil
}

func (c *Client) BusRoutes(ctx context.Context, q BusRouteQuery) (*BusRoutesResult, string, error) {
	station := func(raw string) string {
		s, err := shared.ValidateKeyword(raw)
		if err != nil {
			return ""
		}
		switch s {
		case "包图":
			return "包玉刚图书馆"
		case "四餐":
			return "第四餐饮大楼"
		}
		return shared.NormalizeSearch(s)
	}
	from, to := station(q.From), station(q.To)
	if from == "" || to == "" || from == to {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	all, _, err := c.BusStops(ctx, BusStopsQuery{})
	if err != nil {
		return nil, "", err
	}
	// Only use the on-campus portion. The extra metro stops and short
	// shuttles at either end do not imply a through service.
	var lines [2][]BusStop
	for i, direction := range []string{"顺时针", "逆时针"} {
		start, end := -1, -1
		platform := []string{"菁菁堂广场(顺向)", "菁菁堂广场(逆向)"}[i]
		for j, s := range all.Items {
			if s.Direction != direction {
				continue
			}
			switch shared.NormalizeSearch(s.Name) {
			case platform:
				if start >= 0 {
					return nil, "", core.NewFailure(core.ErrResponse)
				}
				start = j
			case "菁菁堂广场(终点站)":
				if end >= 0 {
					return nil, "", core.NewFailure(core.ErrResponse)
				}
				end = j
			}
		}
		if start < 0 || end <= start+1 {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		for _, stop := range all.Items[start+1 : end] {
			if stop.Direction != direction || strings.Contains(stop.Name, "菁菁堂") || strings.Contains(stop.Name, "地铁站") {
				return nil, "", core.NewFailure(core.ErrResponse)
			}
		}
		lines[i] = all.Items[start : end+1]
	}
	a, origin, err := busRoutePositions(lines, from, true)
	if err != nil {
		return nil, "", err
	}
	b, destination, err := busRoutePositions(lines, to, false)
	if err != nil {
		return nil, "", err
	}
	if origin == destination {
		return nil, "", &core.Failure{Code: core.ErrUsage, Message: "上车站和下车站相同。请指定不同的站点。"}
	}
	out := &BusRoutesResult{URL: all.URL, Note: "仅按闵行校内站序查同方向区间，按站数从少到多排列。不跨菁菁堂终点，不含地铁站短驳。班次及执行日期请用上车站编号和方向另查，站数不代表用时。"}
	for i, line := range lines {
		if a[i] >= 0 && b[i] > a[i] {
			out.Items = append(out.Items, BusRoute{Direction: line[0].Direction, StopCount: b[i] - a[i], Stops: line[a[i] : b[i]+1]})
		}
	}
	if len(out.Items) == 0 {
		return nil, "", &core.Failure{Code: core.ErrNotFound, Message: "校内站序中未找到同方向且不跨终点的区间。请核对站点和方向。"}
	}
	slices.SortStableFunc(out.Items, func(a, b BusRoute) int { return a.StopCount - b.StopCount })
	text := shared.FormatRows(out.Items, nil, func(route BusRoute) string {
		var names []string
		for _, s := range route.Stops {
			names = append(names, s.Name)
		}
		return fmt.Sprintf("%s  乘坐 %d 站  上车站 id=%d\n%s", route.Direction, route.StopCount, route.Stops[0].ID, strings.Join(names, " → "))
	})
	return out, text + "\n" + out.Note + "\n" + out.URL, nil
}

func (c *Client) BusTimetable(ctx context.Context, q BusTimetableQuery) (*BusTimetable, string, error) {
	if q.ID < 1 || q.ID > 999999999 || q.Direction == "" {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	list, _, err := c.BusStops(ctx, BusStopsQuery{Direction: q.Direction})
	if err != nil {
		return nil, "", err
	}
	i := slices.IndexFunc(list.Items, func(stop BusStop) bool { return stop.ID == q.ID })
	if i < 0 {
		return nil, "", core.NewFailure(core.ErrNotFound)
	}
	body, err := campuslife.Get(ctx, c.Public, busURL(q.Direction)+"timetable/"+strconv.Itoa(q.ID))
	if err != nil {
		return nil, "", err
	}
	var response struct {
		Success bool `json:"success"`
		Data    []struct {
			Date string `json:"execution_date"`
			Time string `json:"time"`
			Kind string `json:"type"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &response) != nil || !response.Success || response.Data == nil || len(response.Data) > 500 {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	now := c.Time().In(shared.Shanghai)
	today := now.Format(time.DateOnly)
	out := &BusTimetable{URL: shared.CampusMap, Stop: list.Items[i], CheckedAt: now.Format(time.RFC3339), Items: []BusTime{}, Note: "以下为站点计划时刻，实际到站以现场为准。"}
	for _, row := range response.Data {
		when, err := time.ParseInLocation("2006-01-02 15:04", row.Date+" "+row.Time, shared.Shanghai)
		if err != nil || len(row.Time) != 5 || len(row.Date) != 10 || row.Kind == "" || len(row.Kind) > 32 || row.Kind != shared.CleanField(row.Kind) {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		item := BusTime{Date: row.Date, Time: row.Time, Kind: row.Kind}
		switch row.Kind {
		case "out/normal":
			item.Label = "从东川路地铁站发车"
		case "normal/in":
			item.Label = "开往东川路地铁站"
		case "normal":
			item.Label = "常规班次"
		}
		out.Items = append(out.Items, item)
		if row.Date == today {
			out.HasToday = true
			if !when.Before(now) && (out.Next == nil || item.Time < out.Next.Time) {
				out.Next = &item
			}
		}
	}
	slices.SortStableFunc(out.Items, func(a, b BusTime) int { return strings.Compare(a.Date+a.Time, b.Date+b.Time) })
	switch {
	case !out.HasToday:
		out.Note = "来源未列出今天的班次，无法判断今天是否运行。" + out.Note
	case out.Next == nil:
		out.Note = "来源列出的今日班次均已过时。" + out.Note
	default:
		out.Note = "今日下一计划时刻 " + out.Next.Time + "。" + out.Note
	}
	text := shared.FormatRows(out.Items, nil, func(item BusTime) string {
		label := item.Label
		if label == "" {
			label = "来源标记 " + item.Kind
		}
		return item.Date + " " + item.Time + "  " + label
	})
	return out, out.Stop.text() + "\n查询时间 " + out.CheckedAt + "\n" + out.Note + "\n" + text + "\n" + out.URL, nil
}

func (c *Client) ShuttleGuide(ctx context.Context, _ struct{}) (*shared.NewsItem, string, error) {
	body, err := c.PostForm(ctx, shuttleGuideSite, url.Values{})
	if err != nil {
		return nil, "", err
	}
	var response struct {
		Code int `json:"code"`
		Data struct {
			Title   string `json:"newsTitle"`
			Content string `json:"newsContent"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &response) != nil || response.Code != 200 || !strings.Contains(response.Data.Title, "班车") {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	doc, err := html.Parse(strings.NewReader(response.Data.Content))
	if err != nil {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	out := &shared.NewsItem{ID: "jtzn", URL: shuttleGuideSite, Title: shared.CleanField(response.Data.Title)}
	// Mark each timetable in its original paragraph so adjacent routes stay distinct.
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode || n.Data != "img" {
			continue
		}
		src := shared.Attr(n, "src")
		if !shuttleImage.MatchString(src) {
			n.AppendChild(&html.Node{Type: html.TextNode, Data: "[此图请查看后勤原文]"})
			continue
		}
		if len(out.Attachments) >= 30 {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		name := fmt.Sprintf("原图 %d", len(out.Attachments)+1)
		out.Attachments = append(out.Attachments, shared.DirectoryEntry{Name: name, URL: "https://houqin.sjtu.edu.cn" + src})
		n.AppendChild(&html.Node{Type: html.TextNode, Data: "[" + name + "]"})
	}
	out.Body = shared.PlainTextNode(doc, 10000)
	if out.Body == "" {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	if len(out.Attachments) == 0 {
		out.Body += "\n未提取到时刻表原图链接，请打开后勤原文核对。"
	}
	text := out.Title + "\n" + out.URL + "\n" + out.Body
	if len(out.Attachments) > 0 {
		text += "\n" + shared.FormatDirectory(out.Attachments)
	}
	return out, text, nil
}
