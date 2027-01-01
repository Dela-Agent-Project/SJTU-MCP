package activity

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

// ActivityOrigin serves both the official login page and the activity API.
const ActivityOrigin = "https://activity.sjtu.edu.cn"

// The API reports authentication failures inside HTTP 200, with data="".
// Decode only the fields needed by this call, after checking the business code.
func (c *Client) activityGet(ctx context.Context, token, path string, params url.Values, dest any) (*int, error) {
	u, _ := url.Parse(ActivityOrigin + "/api/v1/" + path)
	u.RawQuery = params.Encode()
	client := core.NewManualHTTPClient()
	client.Transport = c.HTTPClient().Transport
	body, _, err := (&Client{Session: account.Session{HTTP: client}}).GetJSON(ctx, u, map[string]string{"Authorization": "Bearer " + token})
	if err != nil {
		return nil, err
	}
	var env struct {
		Code  int             `json:"code"`
		Data  json.RawMessage `json:"data"`
		Total *int            `json:"total"`
	}
	if json.Unmarshal(body, &env) != nil {
		return nil, core.NewFailure(core.ErrResponse)
	}
	switch env.Code {
	case 200:
	case 401:
		return nil, core.NewFailure(core.ErrExpired)
	case 403:
		return nil, core.NewFailure(core.ErrDenied)
	case 404:
		return nil, core.NewFailure(core.ErrNotFound)
	case 429:
		return nil, core.NewFailure(core.ErrRateLimit)
	default:
		return nil, core.NewFailure(core.ErrResponse)
	}
	if string(env.Data) == "null" || json.Unmarshal(env.Data, dest) != nil {
		return nil, core.NewFailure(core.ErrResponse)
	}
	return env.Total, nil
}

func (c *Client) CheckActivity(ctx context.Context, token string) error {
	var user struct {
		ID json.Number `json:"id"`
	}
	if _, err := c.activityGet(ctx, token, "profile", nil, &user); err != nil {
		return err
	}
	if user.ID == "" || user.ID == "0" {
		return core.NewFailure(core.ErrResponse)
	}
	return nil
}

type ActivityType struct {
	ID    int    `json:"id"`
	Label string `json:"label"`
}
type ActivityTypes struct {
	Items []ActivityType `json:"items"`
}

func (c *Client) ListActivityTypes(ctx context.Context, _ struct{}) (*ActivityTypes, string, error) {
	out, err := core.WithCredential(ctx, c.Store, core.ServiceActivity, core.ValidateToken, func(token, _ string) (*ActivityTypes, error) {
		result := &ActivityTypes{}
		if _, err := c.activityGet(ctx, token, "system/activity_type", url.Values{"isAll": {"true"}}, &result.Items); err != nil {
			return nil, err
		}
		for i := range result.Items {
			item := &result.Items[i]
			item.Label = shared.CleanField(item.Label)
			if item.ID <= 0 || item.Label == "" {
				return nil, core.NewFailure(core.ErrResponse)
			}
		}
		return result, nil
	})
	if err != nil {
		return nil, "", err
	}
	return out, shared.FormatRows(out.Items, nil, func(t ActivityType) string { return fmt.Sprintf("#%d %s", t.ID, t.Label) }), nil
}

type ActivityListQuery struct {
	Type      *int   `json:"type,omitempty" jsonschema:"活动类型编号，来自 list_sjtu_activity_types。默认 1。请勿当作全部类型。"`
	Page      *int   `json:"page,omitempty" jsonschema:"从 1 开始，每页 20 项。热门列表不分页。"`
	Query     string `json:"query,omitempty" jsonschema:"只在当前页按名称、主办方、主讲人或地点筛选。"`
	Available bool   `json:"available,omitempty" jsonschema:"仅列平台标为可报名且有名额的活动。与热门列表互斥。"`
	Hot       bool   `json:"hot,omitempty" jsonschema:"改查本类型热门活动，不可同时指定 page 或 available。"`
}
type ActivityQuery struct {
	ID int `json:"id" jsonschema:"list_sjtu_activities 返回的活动编号。"`
}

type Activity struct {
	ID                 int    `json:"id"`
	Name               string `json:"name"`
	Sponsor            string `json:"sponsor,omitempty"`
	Presenter          string `json:"presenter,omitempty"`
	Address            string `json:"address,omitempty"`
	Starts             string `json:"starts,omitempty"`
	Ends               string `json:"ends,omitempty"`
	RegistrationStarts string `json:"registrationStarts,omitempty"`
	RegistrationEnds   string `json:"registrationEnds,omitempty"`
	Method             string `json:"method,omitempty"`
	Capacity           *int   `json:"capacity,omitempty"`
	Registered         *int   `json:"registered,omitempty"`
	SignedUp           *bool  `json:"signedUp,omitempty"`
	URL                string `json:"url"`
}

type ActivityPage struct {
	Type        int        `json:"type"`
	Page        int        `json:"page,omitempty"`
	SourceTotal *int       `json:"sourceTotal,omitempty"`
	Items       []Activity `json:"items"`
	NextPage    *int       `json:"nextPage,omitempty"`
}

type activityRegistration struct {
	Method       int      `json:"method"`
	Capacity     *int     `json:"person_num"`
	Registration []string `json:"registration_time"`
}
type activityRecord struct {
	activityRegistration
	ID         int      `json:"id"`
	HotID      int      `json:"activity_id"`
	Name       string   `json:"name"`
	Sponsor    string   `json:"sponsor"`
	Presenter  string   `json:"presenter"`
	Address    string   `json:"address"`
	Times      []string `json:"activity_time"`
	Registered *int     `json:"signed_up_num"`
}

func activityRange(times []string) (string, string, error) {
	if len(times) == 0 {
		return "", "", nil
	}
	if len(times) != 2 {
		return "", "", core.NewFailure(core.ErrResponse)
	}
	for _, s := range times {
		if s != "" {
			if _, err := time.ParseInLocation(time.DateTime, s, shared.Shanghai); err != nil {
				return "", "", core.NewFailure(core.ErrResponse)
			}
		}
	}
	return times[0], times[1], nil
}

func (r activityRecord) project() (Activity, error) {
	a := Activity{ID: r.ID, Name: shared.CleanField(r.Name), Address: shared.CleanField(r.Address), Sponsor: shared.CleanField(r.Sponsor), Presenter: shared.CleanField(r.Presenter), Capacity: r.Capacity, Registered: r.Registered}
	if a.ID <= 0 || a.Name == "" || a.Capacity != nil && *a.Capacity < 0 || a.Registered != nil && *a.Registered < 0 {
		return Activity{}, core.NewFailure(core.ErrResponse)
	}
	var err error
	if a.Starts, a.Ends, err = activityRange(r.Times); err != nil {
		return Activity{}, err
	}
	if a.RegistrationStarts, a.RegistrationEnds, err = activityRange(r.Registration); err != nil {
		return Activity{}, err
	}
	methods := [...]string{"", "线上审核", "线下报名", "先到先得", "无需报名", "随机录取", "跳转报名"}
	if r.Method > 0 && r.Method < len(methods) {
		a.Method = methods[r.Method]
	} else {
		a.Method = "方式未明，请看原页"
	}
	// The web app pads decimal ids with spaces before encoding them.
	id := strconv.Itoa(a.ID)
	id += strings.Repeat(" ", (3-len(id)%3)%3)
	a.URL = ActivityOrigin + "/activity/detail/" + base64.StdEncoding.EncodeToString([]byte(id))
	return a, nil
}

func renderActivity(a Activity) string {
	var text strings.Builder
	fmt.Fprintf(&text, "#%d %s  %s\n", a.ID, a.Name, a.Method)
	if a.Starts != "" || a.Ends != "" {
		fmt.Fprintf(&text, "活动  %s 至 %s\n", a.Starts, a.Ends)
	}
	if a.RegistrationStarts != "" || a.RegistrationEnds != "" {
		fmt.Fprintf(&text, "报名  %s 至 %s\n", a.RegistrationStarts, a.RegistrationEnds)
	}
	for _, pair := range [][2]string{{"地点", a.Address}, {"主办", a.Sponsor}, {"主讲", a.Presenter}} {
		if pair[1] != "" {
			fmt.Fprintln(&text, pair[0], pair[1])
		}
	}
	if a.Registered != nil {
		fmt.Fprintf(&text, "已报名 %d 人\n", *a.Registered)
	}
	if a.Capacity != nil && *a.Capacity > 0 {
		fmt.Fprintf(&text, "名额 %d 人\n", *a.Capacity)
	}
	if a.SignedUp != nil {
		status := "未报名"
		if *a.SignedUp {
			status = "已报名"
		}
		fmt.Fprintln(&text, "本人", status)
	}
	return text.String() + a.URL
}

func (c *Client) ListActivities(ctx context.Context, q ActivityListQuery) (*ActivityPage, string, error) {
	const size = 20
	kind, page := 1, 1
	if q.Type != nil {
		kind = *q.Type
	}
	if q.Page != nil {
		page = *q.Page
	}
	if kind <= 0 || page < 1 || page > 10000 || q.Hot && (q.Available || q.Page != nil) {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	_, needle, err := shared.PageFilter(q.Query, page)
	if err != nil {
		return nil, "", err
	}
	params := url.Values{"activity_type_id": {strconv.Itoa(kind)}}
	path := "activity/list/home"
	if q.Hot {
		path = "hot/list"
		params.Set("fill", "1")
	} else {
		params.Set("page", strconv.Itoa(page))
		params.Set("per_page", strconv.Itoa(size))
		params.Set("time_sort", "desc")
		params.Set("can_apply_with_quota", strconv.FormatBool(q.Available))
	}
	out, err := core.WithCredential(ctx, c.Store, core.ServiceActivity, core.ValidateToken, func(token, _ string) (*ActivityPage, error) {
		var rows []activityRecord
		total, err := c.activityGet(ctx, token, path, params, &rows)
		if err != nil {
			return nil, err
		}
		result := &ActivityPage{Items: []Activity{}, Type: kind}
		if q.Hot {
			if len(rows) > 100 {
				return nil, core.NewFailure(core.ErrResponse)
			}
		} else {
			if total == nil || *total < 0 || len(rows) > size || len(rows) > *total {
				return nil, core.NewFailure(core.ErrResponse)
			}
			result.Page, result.SourceTotal = page, total
			if page*size < *total && page < 10000 {
				result.NextPage = new(page + 1)
			}
		}
		for _, r := range rows {
			if q.Hot {
				r.ID = r.HotID
			}
			a, err := r.project()
			if err != nil {
				return nil, err
			}
			if needle == "" || strings.Contains(shared.NormalizeSearch(strings.Join([]string{a.Name, a.Sponsor, a.Presenter, a.Address}, " ")), needle) {
				result.Items = append(result.Items, a)
			}
		}
		return result, nil
	})
	if err != nil {
		return nil, "", err
	}
	return out, fmt.Sprintf("第二课堂 · 类型 %d（上海时间，关键词只筛选本页，报名以平台为准）\n", kind) + shared.FormatRows(out.Items, out.NextPage, renderActivity), nil
}

func (c *Client) GetActivity(ctx context.Context, q ActivityQuery) (*Activity, string, error) {
	if q.ID <= 0 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	out, err := core.WithCredential(ctx, c.Store, core.ServiceActivity, core.ValidateToken, func(token, _ string) (*Activity, error) {
		var item struct {
			Base       activityRecord        `json:"base_info"`
			Sign       *activityRegistration `json:"sign_up_info"`
			SignedUp   *bool                 `json:"in_signed_up"`
			Registered *int                  `json:"signed_up_num"`
		}
		if _, err := c.activityGet(ctx, token, "activity/"+strconv.Itoa(q.ID), nil, &item); err != nil {
			return nil, err
		}
		if item.Base.ID != q.ID || item.Sign == nil {
			return nil, core.NewFailure(core.ErrResponse)
		}
		r := item.Base
		r.Method, r.Capacity, r.Registered = item.Sign.Method, item.Sign.Capacity, item.Registered
		if len(item.Sign.Registration) != 0 {
			r.Registration = item.Sign.Registration
		}
		a, err := r.project()
		if err != nil {
			return nil, err
		}
		a.SignedUp = item.SignedUp
		return &a, nil
	})
	if err != nil {
		return nil, "", err
	}
	return out, renderActivity(*out) + "\n时间按上海时间显示。请在原页核对录取条件并手动报名。", nil
}
