package services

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
)

const busSite = "https://campuslife.sjtu.edu.cn/api/v1/shuttle/918484/"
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

// A stop's outer ID identifies a position on one direction of the line.
// The nested station.id is shared by the two directions and by both terminals.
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
		keyword, err := ValidateKeyword(q.Query)
		if err != nil {
			return nil, "", err
		}
		filter = NormalizeSearch(keyword)
	}
	out := &BusStopsResult{URL: campusMap, Items: []BusStop{}}
	for _, direction := range directions {
		body, err := c.publicRequest(ctx, busURL(direction)+"stations", nil)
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
			name := CleanField(row.Station.Name)
			if name == "" || row.Index != i+1 || row.ID < 1 || row.ID > 999999999 || seen[row.ID] {
				return nil, "", core.NewFailure(core.ErrResponse)
			}
			seen[row.ID] = true
			if strings.Contains(NormalizeSearch(name), filter) {
				out.Items = append(out.Items, BusStop{Direction: direction, Index: row.Index, ID: row.ID, Name: name})
			}
		}
	}
	text := FormatRows(out.Items, nil, BusStop.text)
	return out, text + "\n" + out.URL, nil
}

func busURL(direction string) string {
	if direction == "顺时针" {
		return busSite + "0/"
	}
	return busSite + "1/"
}

func (s BusStop) text() string {
	return fmt.Sprintf("%s 第 %d 站  %s  [id=%d]", s.Direction, s.Index, s.Name, s.ID)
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
	body, err := c.publicRequest(ctx, busURL(q.Direction)+"timetable/"+strconv.Itoa(q.ID), nil)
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
	now := c.now().In(shanghaiLoc)
	today := now.Format(time.DateOnly)
	out := &BusTimetable{URL: campusMap, Stop: list.Items[i], CheckedAt: now.Format(time.RFC3339), Items: []BusTime{}, Note: "以下为站点计划时刻，实际到站以现场为准。"}
	for _, row := range response.Data {
		when, err := time.ParseInLocation("2006-01-02 15:04", row.Date+" "+row.Time, shanghaiLoc)
		if err != nil || len(row.Time) != 5 || len(row.Date) != 10 || row.Kind == "" || len(row.Kind) > 32 || row.Kind != CleanField(row.Kind) {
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
	text := FormatRows(out.Items, nil, func(item BusTime) string {
		label := item.Label
		if label == "" {
			label = "来源标记 " + item.Kind
		}
		return item.Date + " " + item.Time + "  " + label
	})
	return out, out.Stop.text() + "\n查询时间 " + out.CheckedAt + "\n" + out.Note + "\n" + text + "\n" + out.URL, nil
}

func (c *Client) ShuttleGuide(ctx context.Context, _ struct{}) (*NewsItem, string, error) {
	body, err := c.publicRequest(ctx, shuttleGuideSite, url.Values{})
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
	out := &NewsItem{ID: "jtzn", URL: shuttleGuideSite, Title: CleanField(response.Data.Title)}
	// Mark each timetable in its original paragraph so adjacent routes stay distinct.
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode || n.Data != "img" {
			continue
		}
		src := attr(n, "src")
		if !shuttleImage.MatchString(src) {
			n.AppendChild(&html.Node{Type: html.TextNode, Data: "[此图请查看后勤原文]"})
			continue
		}
		if len(out.Attachments) >= 30 {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		name := fmt.Sprintf("原图 %d", len(out.Attachments)+1)
		out.Attachments = append(out.Attachments, DirectoryEntry{Name: name, URL: "https://houqin.sjtu.edu.cn" + src})
		n.AppendChild(&html.Node{Type: html.TextNode, Data: "[" + name + "]"})
	}
	out.Body = plainTextNode(doc, 10000)
	if out.Body == "" {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	if len(out.Attachments) == 0 {
		out.Body += "\n未提取到时刻表原图链接，请打开后勤原文核对。"
	}
	text := out.Title + "\n" + out.URL + "\n" + out.Body
	if len(out.Attachments) > 0 {
		text += "\n" + FormatDirectory(out.Attachments)
	}
	return out, text, nil
}
