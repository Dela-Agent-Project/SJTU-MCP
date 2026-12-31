package services

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"golang.org/x/net/html"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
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
	page, filter, err := pageFilter(q.Query, q.Page)
	if err != nil {
		return nil, "", err
	}
	if q.Since == "today" {
		q.Since = ShanghaiDay(c.now())
	}
	for _, d := range []string{q.Since, q.Before} {
		if d != "" && lectureDay(d) != d {
			return nil, "", core.NewFailure(core.ErrUsage)
		}
	}
	if q.Before != "" && q.Since >= q.Before {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	target := newsListURL(newsSite, "xsjz", page)
	doc, err := c.publicHTML(ctx, target)
	if err != nil {
		return nil, "", err
	}
	out := &LecturePage{Page: page, URL: target, Since: q.Since, Before: q.Before, NextPage: newsNextPage(doc, page), Items: []Lecture{}}
	seen := map[string]bool{}
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode || n.Data != "a" {
			continue
		}
		path := attr(n, "href")
		id := strings.TrimSuffix(strings.TrimPrefix(path, "/"), ".html")
		if path != "/"+id+".html" || !lectureID.MatchString(id) || seen[id] {
			continue
		}
		title := publicField(firstClass(n, "title"))
		if title == "" {
			continue
		}
		when := publicField(firstClass(n, "time"))
		day := lectureDay(when)
		if day == "" {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		seen[id] = true
		if day < q.Since || q.Before != "" && day >= q.Before {
			continue
		}
		it := Lecture{ID: id, Title: title, Time: when, URL: newsSite + path,
			Series: publicField(firstClass(n, "tag")), Location: publicField(firstClass(n, "address")), Speaker: publicField(firstClass(n, "person"))}
		if strings.Contains(NormalizeSearch(strings.Join([]string{it.Title, it.Series, it.Speaker, it.Location}, " ")), filter) {
			out.Items = append(out.Items, it)
		}
	}
	if len(seen) == 0 || len(seen) > 100 {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	return out, fmt.Sprintf("新闻学术网第 %d 页，按开讲日期筛选\n%s", page, FormatRows(out.Items, out.NextPage, Lecture.text)), nil
}

func (c *Client) ReadLecture(ctx context.Context, q LectureReadQuery) (*Lecture, string, error) {
	if !lectureID.MatchString(q.ID) {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	target := newsSite + "/" + q.ID + ".html"
	doc, err := c.publicHTML(ctx, target)
	if err != nil {
		return nil, "", err
	}
	info := firstClass(doc, "LectureInfo")
	body := firstClass(doc, "Article_content")
	if info == nil || body == nil {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	field := func(class, label string) string {
		return strings.TrimSpace(strings.TrimPrefix(publicField(firstClass(info, class)), label+"："))
	}
	head := firstClass(doc, "Article-title")
	var series string
	if subtitle := firstTag(head, "small"); subtitle != nil {
		series = strings.TrimSpace(strings.TrimPrefix(publicField(subtitle), "—"))
		subtitle.Parent.RemoveChild(subtitle)
	}
	out := &Lecture{ID: q.ID, URL: target, Title: publicField(head), Series: series,
		Time: field("LectureTime", "讲座时间"), Location: field("LectureAdd", "讲座地点"),
		Speaker: field("LecturePerson", "主讲人"), Organizer: field("LectureUnit", "主办单位"),
		Body: plainTextNode(body, 8000)}
	if out.Title == "" || lectureDay(out.Time) == "" {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	if out.Body == "" {
		out.Body = "请打开原文查看讲座详情或海报。"
	}
	return out, out.text() + "\n" + out.Body, nil
}
