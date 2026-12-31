package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

const careerSite = "https://www.job.sjtu.edu.cn/career/"

var careerID = regexp.MustCompile(`^[1-9]\d{0,19}$`)

// A dot in a job title (Node.js, ASP.NET) need not introduce a web address.
var careerLink = regexp.MustCompile(`(?i)(?:(?:https?:)?//|www\.|(?:[\w-]+\.)+[a-z]{2,}[:/?#])[^[:space:]，。；、（）]*|(?:[\w-]+\.)+(?:cn|com|org|edu|io|cc|top|us)\b`)

type CareerEventsQuery struct {
	Kind  string `json:"kind,omitempty" jsonschema:"talk 专场宣讲会（默认）、online 空中宣讲会、fair 大型双选会。"`
	When  string `json:"when,omitempty" jsonschema:"upcoming 即将举办（默认）、all 含往期。两类宣讲会还支持 today、tomorrow 或举办日期 YYYY-MM-DD。按上海时间。"`
	Query string `json:"query,omitempty" jsonschema:"向交大就业网提交单位名或宣讲会主题。双选会按主题搜索。"`
	Page  *int   `json:"page,omitempty" jsonschema:"就业网原始页码，从 1 开始，每页 10 条。"`
}

type CareerEvent struct {
	Title    string `json:"title"`
	Start    string `json:"start"`
	End      string `json:"end,omitempty"`
	Location string `json:"location,omitempty"`
	Status   string `json:"status"`
	URL      string `json:"url,omitempty"`
}

type CareerEventsPage struct {
	Kind     string        `json:"kind"`
	When     string        `json:"when"`
	Page     int           `json:"page"`
	NextPage *int          `json:"nextPage,omitempty"`
	Items    []CareerEvent `json:"items"`
	Note     string        `json:"note"`
	URL      string        `json:"url"`
}

// Only decode fields used by the public listings, never registration or meeting links.
type careerRow struct {
	TalkID     string `json:"xjhid"`
	TalkTitle  string `json:"xjhzt"`
	Format     string `json:"jbxs"`
	Date       string `json:"jbrq"`
	Hours      string `json:"jbsjdmc"`
	Campus     string `json:"jbxqmc"`
	Room       string `json:"cdmc"`
	Status     string `json:"shzt"`
	FairID     string `json:"zphid"`
	FairTitle  string `json:"zphzt"`
	FairType   string `json:"zphlb"`
	FairStatus string `json:"fbztmc"`
	Start      string `json:"jbkssj"`
	End        string `json:"jbjssj"`
	Place      string `json:"jbdd"`
}

func careerField(s string) string {
	return CleanField(careerLink.ReplaceAllString(PlainTextHTML(s, 500), "[链接已省略]"))
}

func (c *Client) careerRows(ctx context.Context, path string, form url.Values, page int) ([]careerRow, *int, error) {
	target := fmt.Sprintf("%s%s/%d/10", careerSite, path, page)
	body, err := c.publicRequest(ctx, target, form)
	if err != nil {
		return nil, nil, err
	}
	var result struct {
		Code int `json:"code"`
		Data struct {
			Page  int         `json:"pageNum"`
			Size  int         `json:"pageSize"`
			Total *int        `json:"total,string"`
			Rows  []careerRow `json:"list"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &result) != nil {
		return nil, nil, core.NewFailure(core.ErrResponse)
	}
	if result.Code == 403 || result.Code == 401 {
		return nil, nil, &core.Failure{Code: core.ErrDenied, Message: "就业网限制了这页内容，请到交大就业网登录查看。"}
	}
	d := result.Data
	if result.Code != 200 || d.Page != page || d.Size != 10 || d.Total == nil || *d.Total < 0 || d.Rows == nil || len(d.Rows) != min(10, max(0, *d.Total-(page-1)*10)) {
		return nil, nil, core.NewFailure(core.ErrResponse)
	}
	if page > 1 && len(d.Rows) == 0 {
		return nil, nil, core.NewFailure(core.ErrNotFound)
	}
	if page*10 < *d.Total {
		if page >= 10000 {
			return nil, nil, core.NewFailure(core.ErrPagination)
		}
		next := page + 1
		return d.Rows, &next, nil
	}
	return d.Rows, nil, nil
}

const careerTime = "2006-01-02 15:04"

func (r careerRow) event(kind string, now time.Time) (CareerEvent, error) {
	bad := core.NewFailure(core.ErrResponse)
	var e CareerEvent
	var canceled bool
	if kind == "fair" {
		if !careerID.MatchString(r.FairID) || r.FairType == "" {
			return e, bad
		}
		e.Title, e.Start, e.End = careerField(r.FairTitle), r.Start, r.End
		canceled = strings.Contains(r.FairStatus, "取消")
		// Type 40 can point to an off-site meeting room. Keep only the list URL.
		if r.FairType != "40" {
			e.Location = careerField(r.Place)
			e.URL = careerSite + "zphxx/view/" + r.FairID
		}
	} else {
		if !careerID.MatchString(r.TalkID) || r.Status == "" || kind == "talk" && r.Format != "01" || kind == "online" && r.Format != "02" {
			return e, bad
		}
		start, end, _ := strings.Cut(r.Hours, "-")
		e.Title = careerField(r.TalkTitle)
		e.Start = r.Date + " " + strings.TrimSpace(start)
		if strings.TrimSpace(end) != "" {
			e.End = r.Date + " " + strings.TrimSpace(end)
		}
		canceled = r.Status == "05"
		if kind == "talk" {
			e.Location = strings.TrimSpace(careerField(r.Campus) + " " + careerField(r.Room))
		}
		e.URL = careerSite + "xjhxx/view/" + r.TalkID
	}
	start, err := time.ParseInLocation(careerTime, e.Start, shanghaiLoc)
	if e.Title == "" || err != nil {
		return e, bad
	}
	var end time.Time
	if e.End != "" {
		end, err = time.ParseInLocation(careerTime, e.End, shanghaiLoc)
		if err != nil || !start.Before(end) {
			return e, bad
		}
	}
	switch {
	case canceled:
		e.Status, e.URL = "已取消", ""
	case now.Before(start):
		e.Status = "即将举办"
	case e.End == "":
		e.Status = "已到开始时间，结束时间未公布"
	case now.Before(end):
		e.Status = "进行中"
	default:
		e.Status = "已结束"
	}
	return e, nil
}

func (c *Client) ListCareerEvents(ctx context.Context, q CareerEventsQuery) (*CareerEventsPage, string, error) {
	usage := core.NewFailure(core.ErrUsage)
	page := 1
	if q.Page != nil {
		if *q.Page < 1 || *q.Page > 10000 {
			return nil, "", usage
		}
		page = *q.Page
	}
	path, listing, key := "xjhxx/search/01", "xjhxx?nrdm=zcxjh1", "dwmc"
	switch q.Kind {
	case "", "talk":
		q.Kind = "talk"
	case "online":
		path, listing = "xjhxx/search/02", "xjhxx/kzxj?nrdm=kzxj1"
	case "fair":
		path, listing, key = "zphxx/search", "zphxx", "zphzt"
	default:
		return nil, "", usage
	}
	form := url.Values{"jbrqFlag": {"10"}}
	if q.Query != "" {
		word, err := ValidateKeyword(q.Query)
		if err != nil {
			return nil, "", err
		}
		form.Set(key, word)
	}
	now := c.now().In(shanghaiLoc)
	switch q.When {
	case "", "upcoming":
		q.When = "upcoming"
		form.Set("jbrqFlag", "00")
	case "all":
	default:
		if q.Kind == "fair" {
			return nil, "", usage
		}
		switch q.When {
		case "today":
			q.When = ShanghaiDay(now)
		case "tomorrow":
			q.When = ShanghaiDay(now.AddDate(0, 0, 1))
		}
		if _, err := time.Parse(time.DateOnly, q.When); err != nil {
			return nil, "", usage
		}
		form.Set("jbrqs", q.When)
	}
	rows, next, err := c.careerRows(ctx, path, form, page)
	if err != nil {
		return nil, "", err
	}
	out := &CareerEventsPage{Kind: q.Kind, When: q.When, Page: page, NextPage: next, Items: []CareerEvent{}, URL: careerSite + listing,
		Note: "按上海时间显示，保留就业网原分页。请到原站确认变动、参与方式和报名要求。"}
	seen := map[string]bool{}
	for _, r := range rows {
		rowID := r.TalkID
		if q.Kind == "fair" {
			rowID = r.FairID
		}
		e, err := r.event(q.Kind, now)
		if err != nil || seen[rowID] || form.Get("jbrqs") != "" && r.Date != q.When {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		seen[rowID] = true
		if q.When == "upcoming" && e.Status != "即将举办" {
			continue
		}
		out.Items = append(out.Items, e)
	}
	text := FormatRows(out.Items, next, func(e CareerEvent) string {
		period := e.Start + "（结束时间待核对）"
		if e.End != "" {
			period = e.Start + " 至 " + e.End
		}
		return strings.TrimSpace(fmt.Sprintf("%s  %s  %s  %s  %s", period, e.Status, e.Title, e.Location, e.URL))
	})
	return out, text + "\n" + out.Note + "\n" + out.URL, nil
}
