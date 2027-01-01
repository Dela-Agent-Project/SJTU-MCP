package news

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

const (
	Site     = "https://news.sjtu.edu.cn"
	mainSite = "https://www.sjtu.edu.cn"
)

var (
	newsID    = regexp.MustCompile(`^(zhxw|jdyw|jdzh|tg)/[0-9]{8}/[0-9]{1,10}$`)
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

func ListURL(site, section string, page int) string {
	if page == 1 {
		return site + "/" + section + "/index.html"
	}
	return fmt.Sprintf("%s/%s/index_%d.html", site, section, page)
}

// The publisher renders pagination in a script. Only read its page numbers.
func NextPage(doc *html.Node, page int) *int {
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode || n.Data != "script" {
			continue
		}
		m := newsPager.FindStringSubmatch(shared.NodeText(n))
		if m != nil && m[1] == strconv.Itoa(page) {
			total, err := strconv.Atoi(m[2])
			if err == nil && total > page && page < 10000 {
				return new(page + 1)
			}
		}
	}
	return nil
}

func (c *Client) ListNews(ctx context.Context, q NewsQuery) (*shared.NewsPage, string, error) {
	page, filter, err := shared.PageFilter(q.Query, q.Page)
	if err != nil {
		return nil, "", err
	}
	site, section, article := Site, "zhxw", "zhxw"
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
	target := ListURL(site, section, page)
	doc, err := c.HTML(ctx, target)
	if err != nil {
		return nil, "", err
	}
	out := &shared.NewsPage{Category: q.Category, URL: target, Page: page, NextPage: NextPage(doc, page), Items: []shared.NewsItem{}}
	seen := map[string]bool{}
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode || n.Data != "a" {
			continue
		}
		href := shared.Attr(n, "href")
		id := strings.TrimSuffix(strings.TrimPrefix(href, "/"), ".html")
		if !strings.HasPrefix(href, "/"+article+"/") || !strings.HasSuffix(href, ".html") || !newsID.MatchString(id) || seen[id] {
			continue
		}
		var title, date string
		if section == "tg" {
			title = shared.PublicField(n)
			date = shared.PublicField(shared.FirstClass(n.Parent, "time"))
		} else {
			title = shared.PublicField(shared.FirstClass(n, "dot"))
			date = shared.PublicField(shared.FirstClass(n, "time"))
		}
		if title == "" {
			continue
		}
		seen[id] = true
		if strings.Contains(shared.NormalizeSearch(title), filter) {
			out.Items = append(out.Items, shared.NewsItem{ID: id, Title: title, Date: shared.PublishedDate(date), URL: site + href})
		}
	}
	if len(seen) == 0 || len(seen) > 100 {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	return out, out.Text(), nil
}

func (c *Client) ReadNews(ctx context.Context, q NewsReadQuery) (*shared.NewsItem, string, error) {
	if !newsID.MatchString(q.ID) {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	site := Site
	if strings.HasPrefix(q.ID, "tg/") {
		site = mainSite
	}
	target := site + "/" + q.ID + ".html"
	doc, err := c.HTML(ctx, target)
	if err != nil {
		return nil, "", err
	}
	head := shared.FirstClass(doc, "Article-title")
	content := shared.FirstClass(doc, "Article_content")
	if head == nil || content == nil {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	out := &shared.NewsItem{ID: q.ID, URL: target, Body: shared.PlainTextNode(content, 12000)}
	for n := range doc.Descendants() {
		if n.Type == html.ElementNode && shared.Attr(n, "id") == "ivs_date" {
			out.Date = shared.PublishedDate(shared.PublicField(n))
			// School notices nest the date in the title.
			if n.Parent == head {
				head.RemoveChild(n)
			}
			break
		}
	}
	out.Title = shared.PublicField(head)
	if out.Title == "" || out.Body == "" {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	return out, fmt.Sprintf("%s  %s\n%s\n%s", out.Date, out.Title, out.URL, out.Body), nil
}
