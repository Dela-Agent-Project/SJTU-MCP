package library

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

const librarySite = "https://old.lib.sjtu.edu.cn/f/content/"

type LibraryDatabasesQuery struct {
	Query string `json:"query,omitempty" jsonschema:"在本机按空格分词，须全部匹配，如工学 会议文献。馆方列出的学科、文献类型、资源类型或语种按完整标签匹配，其余词匹配中英文名称。留空浏览目录。"`
	Page  int    `json:"page,omitempty" jsonschema:"页码，从 1 开始，每页 10 条。"`
}

type LibraryDatabase struct {
	Name        string `json:"name"`
	EnglishName string `json:"englishName,omitempty"`
	Subjects    string `json:"subjects,omitempty"`
	Resources   string `json:"resources,omitempty"`
	Documents   string `json:"documents,omitempty"`
	Languages   string `json:"languages,omitempty"`
	URL         string `json:"url"`
}

type LibraryDatabasesPage struct {
	Items    []LibraryDatabase `json:"items"`
	Page     int               `json:"page"`
	NextPage *int              `json:"nextPage,omitempty"`
	Total    int               `json:"total"`
	Note     string            `json:"note"`
}

func (c *Client) LibraryDatabases(ctx context.Context, q LibraryDatabasesQuery) (*LibraryDatabasesPage, string, error) {
	page, filter, err := shared.PageFilter(q.Query, q.Page)
	if err != nil {
		return nil, "", err
	}
	const site = "https://old.lib.sjtu.edu.cn/f/database/"
	body, err := c.PostForm(ctx, site+"getsearchdata.shtml", url.Values{"pageIndex": {"1"}})
	if err != nil {
		return nil, "", err
	}
	// A blank search returns the entire catalog. Do not expose off-site
	// links, arbitrary HTML descriptions or vendor login parameters.
	var resp struct {
		Count int `json:"allcount"`
		Rows  []struct {
			ID          int    `json:"id"`
			Name        string `json:"name"`
			EnglishName string `json:"ename"`
			Subjects    string `json:"themeNames"`
			Resources   string `json:"resourceTypeNames"`
			Documents   string `json:"wenxianTypeNames"`
			Languages   string `json:"languageNames"`
		} `json:"detailinfo"`
	}
	if json.Unmarshal(body, &resp) != nil || resp.Count < 1 || resp.Count > 2000 || resp.Count != len(resp.Rows) {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	// Recognize the library's own tags first. A substring search for 理学
	// would otherwise also match 管理学, including in a database title.
	tags := map[string]map[int]bool{}
	for _, row := range resp.Rows {
		for _, tag := range strings.Split(shared.NormalizeSearch(row.Subjects+","+row.Resources+","+row.Documents+","+row.Languages), ",") {
			tag = strings.TrimSpace(tag)
			if tags[tag] == nil {
				tags[tag] = map[int]bool{}
			}
			tags[tag][row.ID] = true
		}
	}
	terms := strings.Fields(filter)
	out := &LibraryDatabasesPage{Items: []LibraryDatabase{}, Page: page, Note: "这是图书馆的数据库目录。收录范围、试用期限及校外访问方式请查馆方详情页。"}
	const size = 10
	start := (page - 1) * size
	seen := map[int]bool{}
records:
	for _, row := range resp.Rows {
		item := LibraryDatabase{Name: shared.CleanField(row.Name), EnglishName: shared.CleanField(row.EnglishName), Subjects: shared.CleanField(row.Subjects), Resources: shared.CleanField(row.Resources), Documents: shared.CleanField(row.Documents), Languages: shared.CleanField(row.Languages)}
		if row.ID <= 0 || row.ID > 999999999 || seen[row.ID] || item.Name == "" {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		seen[row.ID] = true
		name := shared.NormalizeSearch(item.Name + " " + item.EnglishName)
		for _, term := range terms {
			if ids := tags[term]; ids != nil {
				if !ids[row.ID] {
					continue records
				}
			} else if !strings.Contains(name, term) {
				continue records
			}
		}
		if out.Total >= start && len(out.Items) < size {
			item.URL = site + "database_detail.shtml?id=" + strconv.Itoa(row.ID)
			out.Items = append(out.Items, item)
		}
		out.Total++
	}
	if out.Total > start+size {
		out.NextPage = new(page + 1)
	}
	text := shared.FormatRows(out.Items, out.NextPage, func(db LibraryDatabase) string {
		name := db.Name
		if db.EnglishName != "" && db.Name != db.EnglishName {
			name += "  " + db.EnglishName
		}
		return name + "\n" + strings.TrimSpace(db.Subjects+"  "+db.Resources+"  "+db.Documents+"  "+db.Languages) + "\n" + db.URL
	})
	if len(out.Items) == 0 && out.Total > 0 {
		text = "页码超出范围，请查看前面的页码。"
	}
	return out, fmt.Sprintf("共 %d 项  %s\n%s", out.Total, out.Note, text), nil
}

type LibraryNoticesQuery struct {
	Query string `json:"query,omitempty" jsonschema:"提交给图书馆新闻通告栏的关键词，如开放、闭馆、考试季；省略查最新一页。"`
	Page  int    `json:"page,omitempty" jsonschema:"页码，从 1 开始。"`
}

func (c *Client) LibraryNotices(ctx context.Context, q LibraryNoticesQuery) (*shared.NewsPage, string, error) {
	page, err := shared.ValidatePage(q.Page)
	if err != nil {
		return nil, "", err
	}
	if q.Query != "" {
		if q.Query, err = shared.ValidateKeyword(q.Query); err != nil {
			return nil, "", err
		}
	}
	form := url.Values{"Lid": {"3"}, "pageIndex": {strconv.Itoa(page)}, "keyword": {q.Query}, "type": {""}, "guanyuan": {""}, "lang": {"zh-cn"}}
	body, err := c.PostForm(ctx, librarySite+"getresultinfo.shtml", form)
	if err != nil {
		return nil, "", err
	}
	var response struct {
		Pages   *int `json:"c"`
		Page    int  `json:"dangqianye"`
		Notices []struct {
			ID      int    `json:"id"`
			Column  int    `json:"lId"`
			Title   string `json:"title"`
			Date    string `json:"publishTime"`
			Content string `json:"content"`
			Summary string `json:"zhaiyao"`
		} `json:"detailinfo"`
	}
	if json.Unmarshal(body, &response) != nil || response.Pages == nil || *response.Pages < 0 || response.Page != page ||
		response.Notices == nil || len(response.Notices) > 20 || (*response.Pages >= page) != (len(response.Notices) > 0) {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	out := &shared.NewsPage{Category: "library", Page: page, URL: librarySite + "list.shtml?Lid=3", Items: []shared.NewsItem{}}
	if page < *response.Pages && page < 10000 {
		out.NextPage = new(page + 1)
	}
	for _, notice := range response.Notices {
		title := shared.CleanField(notice.Title)
		if notice.ID < 1 || notice.Column != 3 || title == "" {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		id := strconv.Itoa(notice.ID)
		item := shared.NewsItem{ID: id, Title: title, URL: librarySite + "detail.shtml?id=" + id + "&lang=zh-cn"}
		date, _, _ := strings.Cut(notice.Date, " ")
		if _, err := time.Parse(time.DateOnly, date); err == nil {
			item.Date = date
		}
		item.Body = shared.PlainTextHTML(notice.Content, 1000)
		if item.Body == "" {
			item.Body = shared.PlainTextHTML(notice.Summary, 1000)
		}
		if item.Body == "" {
			item.Body = "请在原网页查看图文内容。"
		}
		out.Items = append(out.Items, item)
	}
	text := shared.FormatRows(out.Items, out.NextPage, func(it shared.NewsItem) string {
		return fmt.Sprintf("%s  %s\n%s\n%s\n", it.Date, it.Title, it.URL, it.Body)
	})
	return out, text, nil
}

type LibraryBranchHours struct {
	Campus string `json:"campus"`
	Branch string `json:"branch"`
	Hours  string `json:"hours"`
	Note   string `json:"note,omitempty"`
}

type LibraryHoursResult struct {
	URL   string               `json:"url"`
	Note  string               `json:"note"`
	Items []LibraryBranchHours `json:"items"`
}

func (c *Client) LibraryHours(ctx context.Context, _ struct{}) (*LibraryHoursResult, string, error) {
	doc, err := c.HTML(ctx, librarySite+"content.shtml?id=1858")
	if err != nil {
		return nil, "", err
	}
	table := shared.FirstTag(doc, "table")
	if table == nil {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	out := &LibraryHoursResult{URL: librarySite + "detail.shtml?id=1858&lang=zh-cn", Note: "这是常规开放表。考试季、节假日或指定日期请另查最新开放通知，以对应日期的通告为准。"}
	// The four columns use independent rowspans, including a shared exam note.
	var values [4]string
	var remaining [4]int
	header := true
	for tr := range table.Descendants() {
		if tr.Type != html.ElementNode || tr.Data != "tr" {
			continue
		}
		col := 0
		for cell := range tr.ChildNodes() {
			if cell.Type != html.ElementNode || cell.Data != "td" && cell.Data != "th" {
				continue
			}
			for col < len(values) && remaining[col] > 0 {
				col++
			}
			if col >= len(values) || shared.HasAttr(cell, "colspan") && shared.Attr(cell, "colspan") != "1" {
				return nil, "", core.NewFailure(core.ErrResponse)
			}
			span := 1
			if raw := shared.Attr(cell, "rowspan"); raw != "" {
				span, err = strconv.Atoi(raw)
				if err != nil || span < 1 || span > 100 {
					return nil, "", core.NewFailure(core.ErrResponse)
				}
			}
			values[col], remaining[col] = shared.PublicField(cell), span
			col++
		}
		for i := range remaining {
			if remaining[i] == 0 {
				return nil, "", core.NewFailure(core.ErrResponse)
			}
			remaining[i]--
		}
		if header {
			if values != [4]string{"校区", "分馆", "开放时间", "备注"} {
				return nil, "", core.NewFailure(core.ErrResponse)
			}
			header = false
			continue
		}
		if values[0] == "" || values[1] == "" || values[2] == "" || len(out.Items) >= 100 {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		out.Items = append(out.Items, LibraryBranchHours{Campus: values[0], Branch: values[1], Hours: values[2], Note: values[3]})
	}
	if len(out.Items) == 0 || remaining != [4]int{} {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	text := shared.FormatRows(out.Items, nil, func(it LibraryBranchHours) string {
		return strings.TrimSpace(fmt.Sprintf("%s · %s  %s  %s", it.Campus, it.Branch, it.Hours, it.Note))
	})
	return out, text + "\n" + out.Note + "\n" + out.URL, nil
}

type LibraryCount struct {
	Name  string `json:"areaName"`
	Count *int   `json:"inCounter"`
}

type LibraryCountsResult struct {
	URL       string         `json:"url"`
	AsOf      string         `json:"asOf"`
	CheckedAt string         `json:"checkedAt"`
	Stale     bool           `json:"stale"`
	Note      string         `json:"note"`
	Items     []LibraryCount `json:"items"`
}

func (c *Client) LibraryCounts(ctx context.Context, _ struct{}) (*LibraryCountsResult, string, error) {
	raw, err := c.Get(ctx, "https://zgrstj.lib.sjtu.edu.cn/cp")
	if err != nil {
		return nil, "", err
	}
	// Parse the single JSONP envelope without evaluating any JavaScript.
	data, ok := bytes.CutPrefix(bytes.TrimSpace(raw), []byte("CountPerson("))
	if !ok {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	data, ok = bytes.CutSuffix(bytes.TrimSuffix(data, []byte(";")), []byte(")"))
	var response struct {
		Timestamp int64          `json:"timestamp"`
		Numbers   []LibraryCount `json:"numbers"`
	}
	if !ok || json.Unmarshal(data, &response) != nil || len(response.Numbers) == 0 || len(response.Numbers) > 50 {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	now := c.Time().In(shared.Shanghai)
	asOf := time.UnixMilli(response.Timestamp).In(shared.Shanghai)
	if asOf.Year() < 2000 || asOf.After(now.Add(5*time.Minute)) {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	out := &LibraryCountsResult{URL: "https://zgrs.lib.sjtu.edu.cn/", AsOf: asOf.Format(time.RFC3339), CheckedAt: now.Format(time.RFC3339), Stale: now.Sub(asOf) > 10*time.Minute, Items: response.Numbers, Note: "人数为馆方统计快照，不能推断可用座位或开闭馆状态。"}
	if out.Stale {
		out.Note = "该快照已超过 10 分钟，仅供历史参考。" + out.Note
	}
	for i, item := range out.Items {
		name := shared.CleanField(item.Name)
		if item.Count == nil || *item.Count < 0 || name == "" {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		out.Items[i].Name = name
	}
	text := shared.FormatRows(out.Items, nil, func(it LibraryCount) string { return fmt.Sprintf("%s  %d 人", it.Name, *it.Count) })
	return out, "馆方统计时间 " + out.AsOf + "\n" + out.Note + "\n" + text + "\n" + out.URL, nil
}
