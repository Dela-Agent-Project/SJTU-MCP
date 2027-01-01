package lectures

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"golang.org/x/net/html"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/news"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

var lectureID = regexp.MustCompile(`^xsjz/[0-9]{8}/[0-9]{1,10}$`)

type LecturesQuery struct {
	Query  string `json:"query,omitempty" jsonschema:"在当前页标题、系列、主讲人或地点中搜索。"`
	Since  string `json:"since,omitempty" jsonschema:"开讲日期起点（含当天），YYYY-MM-DD 或 today，按上海日期。"`
	Before string `json:"before,omitempty" jsonschema:"开讲日期终点（不含当天），YYYY-MM-DD。"`
	Page   int    `json:"page,omitempty" jsonschema:"来源页码，从 1 开始，官网未按开讲时间严格排序。"`
}

type LectureReadQuery struct {
	ID string `json:"id" jsonschema:"list_sjtu_lectures 返回的完整 id，保留 xsjz 前缀。"`
}

type Lecture struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Series    string `json:"series,omitempty"`
	Time      string `json:"time"`
	Location  string `json:"location,omitempty"`
	Speaker   string `json:"speaker,omitempty"`
	Organizer string `json:"organizer,omitempty"`
	Body      string `json:"body,omitempty"`
	URL       string `json:"url"`
}

type LecturePage struct {
	Page     int       `json:"page"`
	NextPage *int      `json:"nextPage,omitempty"`
	Since    string    `json:"since,omitempty"`
	Before   string    `json:"before,omitempty"`
	URL      string    `json:"url"`
	Items    []Lecture `json:"items"`
}

func lectureDay(value string) string {
	date, _, _ := strings.Cut(value, " ")
	if _, err := time.Parse(time.DateOnly, date); err != nil {
		return ""
	}
	return date
}

func (l Lecture) text() string {
	parts := []string{l.Time, l.Title, l.Series, l.Speaker, l.Location, l.Organizer}
	return fmt.Sprintf("%s  [%s]\n%s", strings.Join(strings.Fields(strings.Join(parts, " ")), " "), l.ID, l.URL)
}

func (c *Client) ListLectures(ctx context.Context, q LecturesQuery) (*LecturePage, string, error) {
	page, filter, err := shared.PageFilter(q.Query, q.Page)
	if err != nil {
		return nil, "", err
	}
	if q.Since == "today" {
		q.Since = shared.ShanghaiDay(c.Time())
	}
	for _, d := range []string{q.Since, q.Before} {
		if d != "" && lectureDay(d) != d {
			return nil, "", core.NewFailure(core.ErrUsage)
		}
	}
	if q.Before != "" && q.Since >= q.Before {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	target := news.ListURL(news.Site, "xsjz", page)
	doc, err := c.HTML(ctx, target)
	if err != nil {
		return nil, "", err
	}
	out := &LecturePage{Page: page, URL: target, Since: q.Since, Before: q.Before, NextPage: news.NextPage(doc, page), Items: []Lecture{}}
	seen := map[string]bool{}
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode || n.Data != "a" {
			continue
		}
		path := shared.Attr(n, "href")
		id := strings.TrimSuffix(strings.TrimPrefix(path, "/"), ".html")
		if path != "/"+id+".html" || !lectureID.MatchString(id) || seen[id] {
			continue
		}
		title := shared.PublicField(shared.FirstClass(n, "title"))
		if title == "" {
			continue
		}
		when := shared.PublicField(shared.FirstClass(n, "time"))
		day := lectureDay(when)
		if day == "" {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		seen[id] = true
		if day < q.Since || q.Before != "" && day >= q.Before {
			continue
		}
		it := Lecture{ID: id, Title: title, Time: when, URL: news.Site + path,
			Series: shared.PublicField(shared.FirstClass(n, "tag")), Location: shared.PublicField(shared.FirstClass(n, "address")), Speaker: shared.PublicField(shared.FirstClass(n, "person"))}
		if strings.Contains(shared.NormalizeSearch(strings.Join([]string{it.Title, it.Series, it.Speaker, it.Location}, " ")), filter) {
			out.Items = append(out.Items, it)
		}
	}
	if len(seen) == 0 || len(seen) > 100 {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	return out, fmt.Sprintf("新闻学术网第 %d 页，按开讲日期筛选\n%s", page, shared.FormatRows(out.Items, out.NextPage, Lecture.text)), nil
}

func (c *Client) ReadLecture(ctx context.Context, q LectureReadQuery) (*Lecture, string, error) {
	if !lectureID.MatchString(q.ID) {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	target := news.Site + "/" + q.ID + ".html"
	doc, err := c.HTML(ctx, target)
	if err != nil {
		return nil, "", err
	}
	info := shared.FirstClass(doc, "LectureInfo")
	body := shared.FirstClass(doc, "Article_content")
	if info == nil || body == nil {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	field := func(class, label string) string {
		return strings.TrimSpace(strings.TrimPrefix(shared.PublicField(shared.FirstClass(info, class)), label+"："))
	}
	head := shared.FirstClass(doc, "Article-title")
	var series string
	if subtitle := shared.FirstTag(head, "small"); subtitle != nil {
		series = strings.TrimSpace(strings.TrimPrefix(shared.PublicField(subtitle), "—"))
		subtitle.Parent.RemoveChild(subtitle)
	}
	out := &Lecture{ID: q.ID, URL: target, Title: shared.PublicField(head), Series: series,
		Time: field("LectureTime", "讲座时间"), Location: field("LectureAdd", "讲座地点"),
		Speaker: field("LecturePerson", "主讲人"), Organizer: field("LectureUnit", "主办单位"),
		Body: shared.PlainTextNode(body, 8000)}
	if out.Title == "" || lectureDay(out.Time) == "" {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	if out.Body == "" {
		out.Body = "请打开原文查看讲座详情或海报。"
	}
	return out, out.text() + "\n" + out.Body, nil
}
