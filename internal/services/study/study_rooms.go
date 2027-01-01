package study

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

type StudyRoomsQuery struct {
	Building string `json:"building,omitempty" jsonschema:"按教学楼全名筛选，如上院或东上院。省略可查看全部楼名。"`
	Query    string `json:"query,omitempty" jsonschema:"在教室名称中查找关键词，如 202。仅在本地筛选。"`
	Page     int    `json:"page,omitempty" jsonschema:"从 1 开始，每页 20 间。"`
}

type StudyRoom struct {
	Building string `json:"building"`
	Name     string `json:"name"`
	Seats    int    `json:"seats,omitempty"`
	People   int    `json:"reportedPeople"`
}

type StudyRoomsResult struct {
	URL       string         `json:"url"`
	CheckedAt string         `json:"checkedAt"`
	Note      string         `json:"note"`
	Buildings map[string]int `json:"buildings"`
	Page      int            `json:"page"`
	NextPage  *int           `json:"nextPage,omitempty"`
	Total     int            `json:"total"`
	Items     []StudyRoom    `json:"items"`
}

func (c *Client) StudyRooms(ctx context.Context, q StudyRoomsQuery) (*StudyRoomsResult, string, error) {
	page, filter, err := shared.PageFilter(q.Query, q.Page)
	if err != nil {
		return nil, "", err
	}
	if q.Building != "" {
		if q.Building, err = shared.ValidateKeyword(q.Building); err != nil {
			return nil, "", err
		}
	}
	body, err := c.PostForm(ctx, "https://ids.sjtu.edu.cn/classRoom/getByFreeClassroomInfo", url.Values{"roomCode": {"LGXQ"}})
	if err != nil {
		return nil, "", err
	}
	// The map service returns a JSON array encoded as a string inside data.
	var response struct {
		Code int `json:"code"`
		Data struct {
			Rooms string `json:"freeClassRoomList"`
		} `json:"data"`
	}
	var rows []struct {
		Building string `json:"buildName"`
		Name     string `json:"name"`
		Kind     string `json:"classRoomType"`
		Seats    int    `json:"seatNum,string"`
		People   *int   `json:"realTimeNum"`
	}
	if json.Unmarshal(body, &response) != nil || response.Code != 200 ||
		json.Unmarshal([]byte(response.Data.Rooms), &rows) != nil || rows == nil || len(rows) > 2000 {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	out := &StudyRoomsResult{
		URL: shared.CampusMap, CheckedAt: c.Time().In(shared.Shanghai).Format(time.RFC3339),
		Note:      "名单来自交大电子地图的自习教室数据源，未提供统计时间。上报人数不能推算空座、开放状态或未来排课，请现场核对。",
		Buildings: make(map[string]int), Page: page, Items: []StudyRoom{},
	}
	seen := make(map[string]bool)
	for _, row := range rows {
		name, building := shared.CleanField(row.Name), shared.CleanField(row.Building)
		if name == "" || building == "" || row.People == nil || *row.People < 0 || row.Seats < 0 || seen[name] ||
			(row.Kind != "自修教室" && row.Kind != "自习教室") {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		seen[name] = true
		out.Buildings[building]++
		if (q.Building == "" || building == q.Building) && strings.Contains(shared.NormalizeSearch(name), filter) {
			out.Items = append(out.Items, StudyRoom{Building: building, Name: name, Seats: row.Seats, People: *row.People})
		}
	}
	slices.SortFunc(out.Items, func(a, b StudyRoom) int { return strings.Compare(a.Name, b.Name) })
	out.Total = len(out.Items)
	const size = 20
	start := min((page-1)*size, out.Total)
	end := min(start+size, out.Total)
	out.Items = out.Items[start:end]
	if end < out.Total {
		out.NextPage = new(page + 1)
	}
	summary := fmt.Sprintf("查询时间 %s\n%s\n", out.CheckedAt, out.Note)
	if len(out.Buildings) > 0 {
		summary += "筛选前各楼教室数  "
	}
	for _, building := range slices.Sorted(maps.Keys(out.Buildings)) {
		summary += fmt.Sprintf("%s %d 间  ", building, out.Buildings[building])
	}
	summary += fmt.Sprintf("\n符合条件 %d 间\n", out.Total)
	text := shared.FormatRows(out.Items, out.NextPage, func(r StudyRoom) string {
		line := fmt.Sprintf("%s  上报 %d 人", r.Name, r.People)
		if r.Seats > 0 {
			line += fmt.Sprintf("  标注 %d 座", r.Seats)
		}
		return line
	})
	return out, summary + text + "\n" + out.URL, nil
}
