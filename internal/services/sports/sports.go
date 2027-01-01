package sports

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/campuslife"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

const sportsSite = "https://sports.sjtu.edu.cn"

type SportsTypesQuery struct {
	Campus string `json:"campus,omitempty" jsonschema:"可指定校区查看项目筛选项，如徐汇。省略查所有校区。"`
}

type SportsTypes struct {
	Campus string   `json:"campus,omitempty"`
	Items  []string `json:"items"`
	Note   string   `json:"note"`
	URL    string   `json:"url"`
}

type SportsVenuesQuery struct {
	Campus string `json:"campus,omitempty" jsonschema:"校区名，如闵行、徐汇、张江等。"`
	Mode   string `json:"mode,omitempty" jsonschema:"individual 个人预约目录（默认），event 专场活动预约目录。"`
	Sport  string `json:"sport,omitempty" jsonschema:"项目全名，如羽毛球。请从 list_sjtu_sports_types 选取。项目名会发给场馆平台。"`
	Query  string `json:"query,omitempty" jsonschema:"在本机筛选场馆名称，如游泳、网球场、气膜。"`
}

type SportsVenue struct {
	Campus string `json:"campus"`
	Name   string `json:"name"`
	Hours  string `json:"hours,omitempty"`
}

type SportsVenues struct {
	Mode  string        `json:"mode"`
	Sport string        `json:"sport,omitempty"`
	Items []SportsVenue `json:"items"`
	Note  string        `json:"note"`
	URL   string        `json:"url"`
}

func (c *Client) sportsTypes(ctx context.Context, campus string) ([]string, error) {
	campusID := ""
	if campus != "" {
		body, err := c.PostForm(ctx, sportsSite+"/manage/campus/list", url.Values{})
		if err != nil {
			return nil, err
		}
		var schools struct {
			Code  *int `json:"code"`
			Total *int `json:"total"`
			Rows  []struct {
				ID   int    `json:"id"`
				Name string `json:"campusName"`
			} `json:"rows"`
		}
		if json.Unmarshal(body, &schools) != nil || schools.Code == nil || *schools.Code != 0 || schools.Total == nil || len(schools.Rows) != *schools.Total || len(schools.Rows) == 0 || len(schools.Rows) > 50 {
			return nil, core.NewFailure(core.ErrResponse)
		}
		for _, row := range schools.Rows {
			name := strings.TrimSuffix(shared.CleanField(row.Name), "校区")
			if name == "" || row.ID <= 0 {
				return nil, core.NewFailure(core.ErrResponse)
			}
			if name == campus {
				if campusID != "" {
					return nil, core.NewFailure(core.ErrResponse)
				}
				campusID = strconv.Itoa(row.ID)
			}
		}
		if campusID == "" {
			return nil, core.NewFailure(core.ErrNotFound)
		}
	}
	body, err := c.PostForm(ctx, sportsSite+"/manage/motionType/typeListByCampus", url.Values{"campusId": {campusID}})
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Name string `json:"venueType"`
	}
	if json.Unmarshal(body, &rows) != nil || rows == nil || len(rows) > 200 {
		return nil, core.NewFailure(core.ErrResponse)
	}
	items := make([]string, 0, len(rows))
	for _, row := range rows {
		name := shared.CleanField(row.Name)
		if name == "" || name != row.Name || len([]rune(name)) > 60 {
			return nil, core.NewFailure(core.ErrResponse)
		}
		items = append(items, name)
	}
	return items, nil
}

func (c *Client) SportsTypes(ctx context.Context, q SportsTypesQuery) (*SportsTypes, string, error) {
	campus, _, err := campuslife.Filter(q.Campus, "")
	if err != nil {
		return nil, "", err
	}
	items, err := c.sportsTypes(ctx, campus)
	if err != nil {
		return nil, "", err
	}
	out := &SportsTypes{Campus: campus, Items: items, URL: sportsSite + "/pc/", Note: "这些是场馆平台提供的筛选项。实际收录场馆请分别查个人、专场活动目录。"}
	label := "全部校区"
	if campus != "" {
		label = campus + "校区"
	}
	text := strings.Join(items, "、")
	if len(items) == 0 {
		text = "没有列出项目。"
	}
	return out, label + "\n" + text + "\n" + out.Note + "\n" + out.URL, nil
}

func (c *Client) SportsVenues(ctx context.Context, q SportsVenuesQuery) (*SportsVenues, string, error) {
	campus, filter, err := campuslife.Filter(q.Campus, q.Query)
	if err != nil {
		return nil, "", err
	}
	if q.Mode == "" {
		q.Mode = "individual"
	}
	flag, label, route := "0", "个人预约目录", "1"
	switch q.Mode {
	case "individual":
	case "event":
		flag, label, route = "1", "专场活动预约目录", "0"
	default:
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	form := url.Values{"flag": {flag}, "pageNum": {"1"}, "pageSize": {"50"}, "venueName": {""}}
	out := &SportsVenues{
		Mode: q.Mode, Items: []SportsVenue{}, URL: sportsSite + "/pc/#/Venue/" + route,
		Note: "时段来自场馆目录。临时闭馆、具体项目时间及余场请在平台核对，查询不会预约。",
	}
	if q.Sport != "" {
		sport, err := shared.ValidateKeyword(q.Sport)
		if err != nil {
			return nil, "", err
		}
		types, err := c.sportsTypes(ctx, "")
		if err != nil {
			return nil, "", err
		}
		for _, name := range types {
			if shared.NormalizeSearch(name) == shared.NormalizeSearch(sport) {
				out.Sport = name
				break
			}
		}
		if out.Sport == "" {
			return nil, "", shared.Failure(core.ErrUsage, "项目名与平台筛选项不符。请用 list_sjtu_sports_types 或 sjtu-mcp sports types 查看全名。")
		}
		form.Set("typeIds[0]", out.Sport)
		label += "  " + out.Sport
	}
	// The public site uses a form POST for catalog reads. No booking endpoints.
	body, err := c.PostForm(ctx, sportsSite+"/manage/venue/list", form)
	if err != nil {
		return nil, "", err
	}
	var result struct {
		Code  *int `json:"code"`
		Total *int `json:"total"`
		Rows  []struct {
			Name   string `json:"venueName"`
			Campus string `json:"campusName"`
			Hours  string `json:"openTime"`
		} `json:"rows"`
	}
	if json.Unmarshal(body, &result) != nil || result.Code == nil || *result.Code != 0 || result.Total == nil || result.Rows == nil || len(result.Rows) > 50 || len(result.Rows) != *result.Total {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	for _, row := range result.Rows {
		name, school := shared.CleanField(row.Name), shared.CleanField(row.Campus)
		if name == "" || school == "" {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		if (campus == "" || strings.TrimSuffix(school, "校区") == campus) && strings.Contains(shared.NormalizeSearch(name), filter) {
			out.Items = append(out.Items, SportsVenue{Name: name, Campus: school, Hours: shared.CleanField(row.Hours)})
		}
	}
	if len(out.Items) == 0 {
		if out.Sport != "" {
			out.Note = "可去掉 sport 改用 query 搜场馆名称。" + out.Note
		}
		out.Note = "当前目录未匹配到场馆，请核对校区和馆名。" + out.Note
	}
	text := shared.FormatRows(out.Items, nil, func(v SportsVenue) string {
		if v.Hours == "" {
			v.Hours = "未注明时段"
		}
		return fmt.Sprintf("%s  %s  %s", v.Campus, v.Name, v.Hours)
	})
	return out, label + "\n" + text + "\n" + out.Note + "\n" + out.URL, nil
}
