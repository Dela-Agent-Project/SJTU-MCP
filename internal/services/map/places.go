package campusmap

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

var (
	mapCampuses     = map[string]string{"闵行": "minhang", "徐汇": "xuhui", "黄浦": "huangpu", "长宁": "changning", "张江": "zhangjiang1"}
	mapCategoryCode = regexp.MustCompile(`^[0-9]{1,16}$`)
)

type PlacesQuery struct {
	Query    string `json:"query" jsonschema:"发给交大电子地图的地点或设施关键词，如陈瑞球、食堂、校门。只填写公开地点名。"`
	Campus   string `json:"campus,omitempty" jsonschema:"闵行（默认）、徐汇、黄浦、长宁或张江。"`
	Category string `json:"category,omitempty" jsonschema:"在结果中按类别筛选，如教学楼、停车场。"`
	Page     int    `json:"page,omitempty" jsonschema:"从 1 开始，每页 20 项。"`
}

type PlaceQuery struct {
	ID int `json:"id" jsonschema:"search_sjtu_places 返回的地点编号。请先核对同名记录的类别。"`
}

type Place struct {
	ID          int            `json:"id"`
	Name        string         `json:"name"`
	Campus      string         `json:"campus"`
	Category    string         `json:"category"`
	URL         string         `json:"url"`
	Address     string         `json:"address,omitempty"`
	Hours       string         `json:"hours,omitempty"`
	Sections    []PlaceSection `json:"sections,omitempty"`
	Description string         `json:"description,omitempty"`
}

type PlaceSection struct {
	Name  string `json:"name"`
	Floor string `json:"floor,omitempty"`
	Hours string `json:"hours,omitempty"`
}

type PlacesPage struct {
	Campus   string  `json:"campus"`
	Page     int     `json:"page"`
	NextPage *int    `json:"nextPage,omitempty"`
	Total    int     `json:"total"`
	Items    []Place `json:"items"`
}

// The public map also sends editor accounts, contact details and raw geometry.
// Only the fields needed for finding the place belong in the tool result.
type mapMarker struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Campus   string `json:"campus"`
	Category string `json:"layer_catalog_name"`
	Code     string `json:"layer_catalog_inner_code"`
	Address  string `json:"addr"`
	Tab      int    `json:"tab_index,string"`
	Details  string `json:"json"`
}

func (c *Client) mapMarkers(ctx context.Context, path string, form url.Values) ([]mapMarker, error) {
	body, err := c.PostForm(ctx, shared.CampusMap+"jmap/"+path, form)
	if err != nil {
		return nil, err
	}
	var data struct {
		Status *int        `json:"status"`
		List   []mapMarker `json:"list"`
	}
	if json.Unmarshal(body, &data) != nil || data.Status == nil || *data.Status != 0 || data.List == nil {
		return nil, core.NewFailure(core.ErrResponse)
	}
	return data.List, nil
}

func (m mapMarker) place() (Place, error) {
	campus := mapCampuses[strings.TrimSuffix(m.Campus, "校区")]
	p := Place{ID: m.ID, Name: shared.CleanField(m.Name), Campus: shared.CleanField(m.Campus), Category: shared.CleanField(m.Category)}
	if p.ID < 1 || p.ID > 999999999 || p.Name == "" || campus == "" || p.Category == "" || !mapCategoryCode.MatchString(m.Code) {
		return Place{}, core.NewFailure(core.ErrResponse)
	}
	// The two Zhangjiang maps share one upstream campus name.
	if campus == "zhangjiang1" && (strings.Contains(p.Name, "李所") || strings.Contains(p.Name, "李政道研究所")) {
		campus = "zhangjiang2"
	}
	params := url.Values{"campus": {campus}, "catalogId": {m.Code}, "layerMarkerId": {strconv.Itoa(p.ID)}, "language": {"zh"}, "dtype": {"2d"}}
	p.URL = shared.CampusMap + "?" + params.Encode()
	return p, nil
}

func (p Place) text() string {
	return fmt.Sprintf("[%d] %s · %s · %s\n%s", p.ID, p.Campus, p.Category, p.Name, p.URL)
}

func (c *Client) SearchPlaces(ctx context.Context, q PlacesQuery) (*PlacesPage, string, error) {
	query, err := shared.ValidateKeyword(q.Query)
	if err != nil {
		return nil, "", err
	}
	campus := strings.TrimSuffix(strings.TrimSpace(q.Campus), "校区")
	if q.Campus == "" {
		campus = "闵行"
	}
	if mapCampuses[campus] == "" {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	page, filter, err := shared.PageFilter(q.Category, q.Page)
	if err != nil {
		return nil, "", err
	}
	form := url.Values{"name": {query}, "campus": {campus + "校区"}, "language": {"zh"}, "dtype": {"2d"}}
	rows, err := c.mapMarkers(ctx, "getMarkers", form)
	if err != nil {
		return nil, "", err
	}
	const size = 20
	start := (page - 1) * size
	out := &PlacesPage{Campus: campus + "校区", Page: page, Items: []Place{}}
	for _, row := range rows {
		place, err := row.place()
		if err != nil || place.Campus != out.Campus {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		if !strings.Contains(shared.NormalizeSearch(place.Category), filter) {
			continue
		}
		if out.Total >= start && len(out.Items) < size {
			out.Items = append(out.Items, place)
		}
		out.Total++
	}
	if out.Total > start+size {
		out.NextPage = new(page + 1)
	}
	return out, shared.FormatRows(out.Items, out.NextPage, Place.text), nil
}

func (c *Client) GetPlace(ctx context.Context, q PlaceQuery) (*Place, string, error) {
	if q.ID < 1 || q.ID > 999999999 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	rows, err := c.mapMarkers(ctx, "getMarkerInfo", url.Values{"markerId": {strconv.Itoa(q.ID)}, "language": {"zh"}})
	if err != nil {
		return nil, "", err
	}
	if len(rows) == 0 {
		return nil, "", core.NewFailure(core.ErrNotFound)
	}
	if len(rows) > 50 {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	out, err := rows[0].place()
	if err != nil {
		return nil, "", err
	}
	// A marker can include additional tabs, e.g. restaurants inside a building.
	seen := map[int]bool{}
	for _, row := range rows {
		if row.ID != q.ID || row.Campus != out.Campus || row.Code != rows[0].Code || row.Tab < 0 || seen[row.Tab] {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		seen[row.Tab] = true
		if row.Tab != 0 {
			// Only the restaurant tab has a known schema. Its value is an array.
			if row.Tab == 1 && row.Category == "食堂" {
				var restaurants []struct {
					Name  string `json:"title"`
					Floor string `json:"floor"`
					Hours string `json:"business_hours"`
				}
				if json.Unmarshal([]byte(row.Details), &restaurants) != nil || len(restaurants) > 50 {
					return nil, "", core.NewFailure(core.ErrResponse)
				}
				for _, unit := range restaurants {
					if title := shared.CleanField(unit.Name); title != "" {
						out.Sections = append(out.Sections, PlaceSection{Name: title, Floor: shared.CleanField(unit.Floor), Hours: shared.PlainTextHTML(unit.Hours, 500)})
					}
				}
			}
			continue
		}
		var fields struct {
			Location string `json:"location"`
			Business string `json:"business_hours"`
			Open     string `json:"open_hours"`
			Desc     string `json:"desc"`
		}
		if strings.TrimSpace(row.Details) != "" && json.Unmarshal([]byte(row.Details), &fields) != nil {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		out.Address = shared.CleanField(row.Address)
		if out.Address == "" {
			out.Address = shared.PlainTextHTML(fields.Location, 500)
		}
		out.Hours = shared.PlainTextHTML(strings.TrimSpace(fields.Business+"\n"+fields.Open), 1000)
		out.Description = shared.PlainTextHTML(fields.Desc, 1500)
	}
	if !seen[0] {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	text := out.text()
	if out.Address != "" {
		text += "\n地址  " + out.Address
	}
	if out.Hours != "" {
		text += "\n地图标注时段（临时调整以现场为准）\n" + out.Hours
	}
	if len(out.Sections) > 0 {
		text += "\n地图单独标注的部分餐厅"
	}
	for _, section := range out.Sections {
		text += "\n" + strings.TrimSpace(section.Floor+" "+section.Name+" "+section.Hours)
	}
	if out.Description != "" {
		text += "\n" + out.Description
	}
	return &out, text, nil
}
