package services

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

const (
	newsSite = "https://news.sjtu.edu.cn"
	mainSite = "https://www.sjtu.edu.cn"
)

var (
	newsID    = regexp.MustCompile(`^(zhxw|jdyw|jdzh|tg)/[0-9]{8}/[0-9]{1,10}$`)
	newsDate  = regexp.MustCompile(`[0-9]{4}年[0-9]{1,2}月[0-9]{1,2}日|[0-9]{4}\.[0-9]{1,2}\.[0-9]{1,2}`)
	newsPager = regexp.MustCompile(`"setPage"\s*,\s*(\d+)\s*,\s*(\d+)`)
)

type NewsQuery struct {
	Category string `json:"category,omitempty" jsonschema:"general 综合新闻（默认）、headlines 交大要闻、research 探索发现、notices 学校通告。"`
	Query    string `json:"query,omitempty" jsonschema:"在当前页标题中筛选的关键词。"`
	Page     int    `json:"page,omitempty" jsonschema:"官网页码，从 1 开始。"`
}

type NewsReadQuery struct {
	ID string `json:"id" jsonschema:"list_sjtu_news 返回的完整 id，包含栏目、日期和编号。"`
}

type NewsItem struct {
	ID          string           `json:"id"`
	Title       string           `json:"title"`
	Date        string           `json:"date,omitempty"`
	URL         string           `json:"url"`
	Body        string           `json:"body,omitempty"`
	Attachments []DirectoryEntry `json:"attachments,omitempty"`
}

type NewsPage struct {
	Category string     `json:"category"`
	URL      string     `json:"url"`
	Page     int        `json:"page"`
	NextPage *int       `json:"nextPage,omitempty"`
	Items    []NewsItem `json:"items"`
}

func newsListURL(site, section string, page int) string {
	if page == 1 {
		return site + "/" + section + "/index.html"
	}
	return fmt.Sprintf("%s/%s/index_%d.html", site, section, page)
}

// The publisher renders pagination in a script. Only read its page numbers.
func newsNextPage(doc *html.Node, page int) *int {
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode || n.Data != "script" {
			continue
		}
		m := newsPager.FindStringSubmatch(nodeText(n))
		if m != nil && m[1] == strconv.Itoa(page) {
			total, err := strconv.Atoi(m[2])
			if err == nil && total > page && page < 10000 {
				return new(page + 1)
			}
		}
	}
	return nil
}

func publishedDate(s string) string {
	for _, layout := range []string{"2006年1月2日", "2006.1.2"} {
		if t, err := time.Parse(layout, newsDate.FindString(s)); err == nil {
			return t.Format(time.DateOnly)
		}
	}
	return ""
}

func pageFilter(raw string, number int) (int, string, error) {
	page, err := ValidatePage(number)
	if err != nil {
		return 0, "", err
	}
	if raw != "" {
		raw, err = ValidateKeyword(raw)
	}
	return page, NormalizeSearch(raw), err
}

func (out *NewsPage) text() string {
	return FormatRows(out.Items, out.NextPage, func(it NewsItem) string {
		return fmt.Sprintf("%s  %s  [%s]\n%s", it.Date, it.Title, it.ID, it.URL)
	})
}

func (c *Client) ListNews(ctx context.Context, q NewsQuery) (*NewsPage, string, error) {
	page, filter, err := pageFilter(q.Query, q.Page)
	if err != nil {
		return nil, "", err
	}
	site, section, article := newsSite, "zhxw", "zhxw"
	switch q.Category {
	case "", "general":
		q.Category = "general"
	case "headlines":
		section, article = "jdyw", "jdyw"
	case "research":
		section, article = "tsfx", "jdzh"
	case "notices":
		site, section, article = mainSite, "tg", "tg"
	default:
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	target := newsListURL(site, section, page)
	doc, err := c.publicHTML(ctx, target)
	if err != nil {
		return nil, "", err
	}
	out := &NewsPage{Category: q.Category, URL: target, Page: page, NextPage: newsNextPage(doc, page), Items: []NewsItem{}}
	seen := map[string]bool{}
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode || n.Data != "a" {
			continue
		}
		href := attr(n, "href")
		id := strings.TrimSuffix(strings.TrimPrefix(href, "/"), ".html")
		if !strings.HasPrefix(href, "/"+article+"/") || !strings.HasSuffix(href, ".html") || !newsID.MatchString(id) || seen[id] {
			continue
		}
		var title, date string
		if section == "tg" {
			title = publicField(n)
			date = publicField(firstClass(n.Parent, "time"))
		} else {
			title = publicField(firstClass(n, "dot"))
			date = publicField(firstClass(n, "time"))
		}
		if title == "" {
			continue
		}
		seen[id] = true
		if strings.Contains(NormalizeSearch(title), filter) {
			out.Items = append(out.Items, NewsItem{ID: id, Title: title, Date: publishedDate(date), URL: site + href})
		}
	}
	if len(seen) == 0 || len(seen) > 100 {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	return out, out.text(), nil
}

func (c *Client) ReadNews(ctx context.Context, q NewsReadQuery) (*NewsItem, string, error) {
	if !newsID.MatchString(q.ID) {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	site := newsSite
	if strings.HasPrefix(q.ID, "tg/") {
		site = mainSite
	}
	target := site + "/" + q.ID + ".html"
	doc, err := c.publicHTML(ctx, target)
	if err != nil {
		return nil, "", err
	}
	head := firstClass(doc, "Article-title")
	content := firstClass(doc, "Article_content")
	if head == nil || content == nil {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	out := &NewsItem{ID: q.ID, URL: target, Body: plainTextNode(content, 12000)}
	for n := range doc.Descendants() {
		if n.Type == html.ElementNode && attr(n, "id") == "ivs_date" {
			out.Date = publishedDate(publicField(n))
			// School notices nest the date in the title.
			if n.Parent == head {
				head.RemoveChild(n)
			}
			break
		}
	}
	out.Title = publicField(head)
	if out.Title == "" || out.Body == "" {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	return out, fmt.Sprintf("%s  %s\n%s\n%s", out.Date, out.Title, out.URL, out.Body), nil
}
