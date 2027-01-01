package career

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

const careerSite = "https://www.job.sjtu.edu.cn/career/"

var careerID = regexp.MustCompile(`^[1-9]\d{0,19}$`)

// A dot in a job title (Node.js, ASP.NET) need not introduce a web address.
var careerLink = regexp.MustCompile(`(?i)(?:(?:https?:)?//|www\.|(?:[\w-]+\.)+[a-z]{2,}[:/?#])[^[:space:]，。；、（）]*|(?:[\w-]+\.)+(?:cn|com|org|edu|io|cc|top|us)\b`)
var careerTechPair = regexp.MustCompile(`(?i)^(?:node\.js|asp\.net)/(?:asp\.net|node\.js|c#|c\+\+|java|python|go|typescript|javascript)\p{Han}*$`)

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

	JobID     string `json:"zpxxid"`
	JobKind   string `json:"xxlb"`
	JobTitle  string `json:"zpzt"`
	Employer  string `json:"dwmc"`
	Industry  string `json:"hyyjmc"`
	Region    string `json:"szxmc"`
	Published string `json:"fbrq"`
	Deadline  string `json:"zpjzrq"`
	RoleNames string `json:"zwmcs"`
}

func careerField(s string) string {
	return shared.CleanField(careerLink.ReplaceAllStringFunc(shared.PlainTextHTML(s, 500), func(link string) string {
		if careerTechPair.MatchString(link) {
			return link
		}
		return "[链接已省略]"
	}))
}

func careerDenied() error {
	return &core.Failure{Code: core.ErrDenied, Message: "就业网限制了这页内容，请到交大就业网登录查看。"}
}

func careerPageNumber(page *int) (int, error) {
	if page == nil {
		return 1, nil
	}
	if *page < 1 {
		return 0, core.NewFailure(core.ErrUsage)
	}
	return shared.ValidatePage(*page)
}

func (c *Client) careerRows(ctx context.Context, path string, form url.Values, page int) ([]careerRow, *int, error) {
	target := fmt.Sprintf("%s%s/%d/10", careerSite, path, page)
	body, err := c.PostForm(ctx, target, form)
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
		return nil, nil, careerDenied()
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
	start, err := time.ParseInLocation(careerTime, e.Start, shared.Shanghai)
	if e.Title == "" || err != nil {
		return e, bad
	}
	var end time.Time
	if e.End != "" {
		end, err = time.ParseInLocation(careerTime, e.End, shared.Shanghai)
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
	page, err := careerPageNumber(q.Page)
	if err != nil {
		return nil, "", err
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
		word, err := shared.ValidateKeyword(q.Query)
		if err != nil {
			return nil, "", err
		}
		form.Set(key, word)
	}
	now := c.Time().In(shared.Shanghai)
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
			q.When = shared.ShanghaiDay(now)
		case "tomorrow":
			q.When = shared.ShanghaiDay(now.AddDate(0, 0, 1))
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
	text := shared.FormatRows(out.Items, next, func(e CareerEvent) string {
		period := e.Start + "（结束时间待核对）"
		if e.End != "" {
			period = e.Start + " 至 " + e.End
		}
		return strings.TrimSpace(fmt.Sprintf("%s  %s  %s  %s  %s", period, e.Status, e.Title, e.Location, e.URL))
	})
	return out, text + "\n" + out.Note + "\n" + out.URL, nil
}

type JobPostingsQuery struct {
	Kind  string `json:"kind,omitempty" jsonschema:"jobs 招聘信息（默认）、internship 实习信息。"`
	Query string `json:"query,omitempty" jsonschema:"单位名称或招聘主题，发往就业网。"`
	Role  string `json:"role,omitempty" jsonschema:"岗位名称，如编译器，发往就业网。"`
	Major string `json:"major,omitempty" jsonschema:"专业名称或简称，发往就业网，结果可含不限专业的岗位。"`
	Page  *int   `json:"page,omitempty" jsonschema:"就业网原始页码，从 1 开始，每页 10 条。"`
}

type JobPostingQuery struct {
	ID   string `json:"id" jsonschema:"search_sjtu_job_postings 返回的公告 id，按字符串原样传入。"`
	Page *int   `json:"page,omitempty" jsonschema:"该公告的岗位页码，从 1 开始，每页 10 条。"`
}

type JobPosting struct {
	ID             string `json:"id"`
	Kind           string `json:"kind"`
	Employer       string `json:"employer"`
	Title          string `json:"title"`
	Industry       string `json:"industry,omitempty"`
	EmployerRegion string `json:"employerRegion,omitempty"`
	Published      string `json:"published"`
	Deadline       string `json:"deadline,omitempty"`
	DeadlineStatus string `json:"deadlineStatus"`
	RoleNames      string `json:"roleNames,omitempty"`
	URL            string `json:"url"`
}

type JobPostingsPage struct {
	Kind     string       `json:"kind"`
	Page     int          `json:"page"`
	NextPage *int         `json:"nextPage,omitempty"`
	Items    []JobPosting `json:"items"`
	Note     string       `json:"note"`
	URL      string       `json:"url"`
}

type JobRole struct {
	Name      string `json:"name"`
	Location  string `json:"location,omitempty"`
	Type      string `json:"type,omitempty"`
	Education string `json:"education,omitempty"`
	Majors    string `json:"majors,omitempty"`
}

type JobPostingDetail struct {
	Posting    JobPosting `json:"posting"`
	Page       int        `json:"page"`
	NextPage   *int       `json:"nextPage,omitempty"`
	TotalRoles int        `json:"totalRoles"`
	Roles      []JobRole  `json:"roles"`
	Note       string     `json:"note"`
}

func (r careerRow) posting(today string) (JobPosting, error) {
	bad := core.NewFailure(core.ErrResponse)
	job := JobPosting{
		ID: r.JobID, Employer: careerField(r.Employer), Title: careerField(r.JobTitle),
		Industry: careerField(r.Industry), EmployerRegion: careerField(r.Region),
		RoleNames: careerField(r.RoleNames), Published: r.Published, Deadline: r.Deadline,
		DeadlineStatus: "截止日期未列出",
	}
	switch r.JobKind {
	case "zpxx":
		job.Kind = "jobs"
	case "sxzpxx":
		job.Kind = "internship"
	default:
		return job, bad
	}
	if _, err := time.Parse(time.DateOnly, job.Published); err != nil || !careerID.MatchString(job.ID) || job.Title == "" || job.Employer == "" {
		return job, bad
	}
	if job.Deadline != "" {
		if _, err := time.Parse(time.DateOnly, job.Deadline); err != nil {
			return job, bad
		}
		switch {
		case job.Deadline < job.Published:
			job.DeadlineStatus = "截止日期早于发布日期，请核对原文"
		case job.Deadline < today:
			job.DeadlineStatus = "已过所列截止日"
		case job.Deadline == today:
			job.DeadlineStatus = "今天截止，具体时间请核对原文"
		default:
			job.DeadlineStatus = "未到所列截止日"
		}
	}
	job.URL = careerSite + "zpxx/view/" + r.JobKind + "/" + job.ID
	return job, nil
}

func (job JobPosting) text() string {
	line := fmt.Sprintf("%s  %s  %s  %s 发布  %s %s", job.ID, job.Employer, job.Title, job.Published, job.Deadline, job.DeadlineStatus)
	if job.Industry != "" {
		line += "  行业 " + job.Industry
	}
	if job.EmployerRegion != "" {
		line += "  单位所在地 " + job.EmployerRegion
	}
	if job.RoleNames != "" {
		line += "  岗位 " + job.RoleNames
	}
	return line + "\n" + job.URL
}

func (c *Client) SearchJobPostings(ctx context.Context, q JobPostingsQuery) (*JobPostingsPage, string, error) {
	page, err := careerPageNumber(q.Page)
	if err != nil {
		return nil, "", err
	}
	section := "zpxx"
	switch q.Kind {
	case "", "jobs":
		q.Kind = "jobs"
	case "internship":
		section = "sxzpxx"
	default:
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	form := url.Values{}
	for name, value := range map[string]string{"dwmc": q.Query, "zwmc": q.Role, "zyyqmc": q.Major} {
		if value != "" {
			word, err := shared.ValidateKeyword(value)
			if err != nil {
				return nil, "", err
			}
			form.Set(name, word)
		}
	}
	rows, next, err := c.careerRows(ctx, "zpxx/search/"+section, form, page)
	if err != nil {
		return nil, "", err
	}
	out := &JobPostingsPage{Kind: q.Kind, Page: page, NextPage: next, Items: []JobPosting{}, URL: careerSite + "zpxx/" + section,
		Note: "结果含往期公告。单位所在地与岗位工作地点可能不同。按上海日期对照截止日，实际投递状态以原文为准。"}
	today := shared.ShanghaiDay(c.Time())
	seen := map[string]bool{}
	for _, r := range rows {
		job, err := r.posting(today)
		if err != nil || job.Kind != q.Kind || seen[job.ID] {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		seen[job.ID] = true
		out.Items = append(out.Items, job)
	}
	return out, shared.FormatRows(out.Items, next, JobPosting.text) + "\n" + out.Note + "\n" + out.URL, nil
}

func (c *Client) GetJobPosting(ctx context.Context, q JobPostingQuery) (*JobPostingDetail, string, error) {
	if !careerID.MatchString(q.ID) {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	page, err := careerPageNumber(q.Page)
	if err != nil {
		return nil, "", err
	}
	// The two official detail pages use the same endpoint, including internships.
	body, err := c.PostForm(ctx, careerSite+"zpxx/data/zpxx/"+q.ID, url.Values{})
	if err != nil {
		return nil, "", err
	}
	var result struct {
		Code int `json:"code"`
		Data struct {
			careerRow
			LoginRequired string `json:"sfdlck"`
			Roles         []struct {
				PostingID string `json:"zpxxid"`
				Name      string `json:"zwmc"`
				Location  string `json:"gzdz"`
				Type      string `json:"gzlxmc"`
				Education string `json:"xlyqmc"`
				Majors    string `json:"zyyqmc"`
			} `json:"zwxxList"`
		} `json:"data"`
	}
	bad := core.NewFailure(core.ErrResponse)
	if json.Unmarshal(body, &result) != nil {
		return nil, "", bad
	}
	d := result.Data
	if result.Code == 401 || result.Code == 403 || result.Code == 200 && d.LoginRequired != "否" {
		return nil, "", careerDenied()
	}
	if result.Code != 200 || d.JobID != q.ID || d.Roles == nil || len(d.Roles) > 500 {
		return nil, "", bad
	}
	job, err := d.posting(shared.ShanghaiDay(c.Time()))
	if err != nil {
		return nil, "", err
	}
	start := (page - 1) * 10
	if page > 1 && start >= len(d.Roles) {
		return nil, "", core.NewFailure(core.ErrNotFound)
	}
	end := min(start+10, len(d.Roles))
	out := &JobPostingDetail{Posting: job, Page: page, TotalRoles: len(d.Roles), Roles: []JobRole{}, Note: "岗位栏可能不完整，请在就业网核对原简章、申请方式和实际截止时间。"}
	if end < len(d.Roles) {
		next := page + 1
		out.NextPage = &next
	}
	for _, row := range d.Roles[start:end] {
		name := careerField(row.Name)
		if name == "" || row.PostingID != "" && row.PostingID != q.ID {
			return nil, "", bad
		}
		out.Roles = append(out.Roles, JobRole{Name: name, Location: careerField(row.Location), Type: careerField(row.Type), Education: careerField(row.Education), Majors: careerField(row.Majors)})
	}
	roles := "未单列岗位。"
	if len(out.Roles) > 0 {
		roles = fmt.Sprintf("共列出 %d 条岗位记录\n", out.TotalRoles) + shared.FormatRows(out.Roles, out.NextPage, func(r JobRole) string {
			line := strings.TrimSpace(r.Name + "  " + r.Type)
			if r.Location != "" {
				line += "  工作地点 " + r.Location
			}
			if r.Education != "" {
				line += "  学历 " + r.Education
			}
			if r.Majors != "" {
				line += "  专业 " + r.Majors
			}
			return line
		})
	}
	return out, job.text() + "\n" + roles + "\n" + out.Note, nil
}
