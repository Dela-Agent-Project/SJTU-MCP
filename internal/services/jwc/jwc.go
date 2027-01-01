package jwc

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

const Site = "https://jwc.sjtu.edu.cn"

var (
	jwcSections = map[string]string{
		"notices": "xwtg/tztg", "teaching": "xwtg/jxyx", "registration": "xwtg/zcxw", "general": "xwtg/tsjy",
		"records": "bszn/xjyxy", "courses": "bszn/zy_ts_kc", "exams": "bszn/xk_ks_lw", "practice": "bszn/sysjjx",
		"calendar": "jxxl/lnxl",
	}
	jwcID         = regexp.MustCompile(`^(info|content)/([0-9]{1,8})/([0-9]{1,10})$`)
	jwcAttachment = regexp.MustCompile(`^/system/_content/download\.jsp\?urltype=news\.DownloadAttachUrl&owner=[0-9]{1,16}&wbfileid=[0-9a-fA-F]{32}$`)
	jwcDate       = regexp.MustCompile(`\d{4}-\d{2}-\d{2}`)
)

type JWCQuery struct {
	Category string `json:"category,omitempty" jsonschema:"通知类 notices 通知通告（默认）、teaching 教学运行、registration 注册学务、general 通识教育。指南类 records 学籍学业、courses 专业、通识、课程、exams 选课考试论文、practice 实验实践。calendar 历年校历。"`
	Query    string `json:"query,omitempty" jsonschema:"只在当前页标题中筛选的关键词。"`
	Page     int    `json:"page,omitempty" jsonschema:"官网显示的页码，从 1 开始。"`
}

type JWCReadQuery struct {
	ID string `json:"id" jsonschema:"list_jwc_notices 返回的完整 id，保留 info 或 content 前缀。"`
}

func jwcArticleURL(id string) string {
	m := jwcID.FindStringSubmatch(id)
	if m == nil {
		return ""
	}
	if m[1] == "info" {
		return Site + "/" + id + ".htm"
	}
	return Site + "/content.jsp?urltype=news.NewsContentUrl&wbtreeid=" + m[2] + "&wbnewsid=" + m[3]
}

func jwcArticleID(base *url.URL, href string) string {
	u, err := base.Parse(href)
	if err != nil || u.Scheme != "https" || u.Host != "jwc.sjtu.edu.cn" || u.User != nil {
		return ""
	}
	switch {
	case u.Path == "/content.jsp" && u.Query().Get("urltype") == "news.NewsContentUrl":
		return "content/" + u.Query().Get("wbtreeid") + "/" + u.Query().Get("wbnewsid")
	case strings.HasPrefix(u.Path, "/info/") && strings.HasSuffix(u.Path, ".htm"):
		return strings.TrimSuffix(u.Path[1:], ".htm")
	}
	return ""
}

// JWC numbers its archive files backwards, with the oldest page at 1.htm.
// Discover the highest file number on the front page and verify the visible
// page number, so a newly published page cannot silently shift our results.
func (c *Client) jwcPage(ctx context.Context, section string, page int) (*html.Node, string, error) {
	base := Site + "/" + section
	target := base + ".htm"
	doc, err := c.HTML(ctx, target)
	if err != nil {
		return nil, "", err
	}
	if page > 1 {
		next := shared.FirstTag(shared.FirstClass(doc, "p_next"), "a")
		if next == nil {
			if shared.FirstClass(doc, "p_next_d") != nil {
				return nil, "", core.NewFailure(core.ErrNotFound)
			}
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		u, _ := url.Parse(target)
		ref, err := u.Parse(shared.Attr(next, "href"))
		if err != nil {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		num, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(ref.String(), base+"/"), ".htm"))
		if err != nil || num < 1 || num > 10000 || ref.String() != fmt.Sprintf("%s/%d.htm", base, num) {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		if page > num+1 {
			return nil, "", core.NewFailure(core.ErrNotFound)
		}
		target = fmt.Sprintf("%s/%d.htm", base, num+2-page)
		doc, err = c.HTML(ctx, target)
		if err != nil {
			return nil, "", err
		}
	}
	if shared.PublicField(shared.FirstClass(doc, "p_no_d")) != strconv.Itoa(page) {
		return nil, "", core.NewFailure(core.ErrPagination)
	}
	return doc, target, nil
}

func (c *Client) ListJWCNotices(ctx context.Context, q JWCQuery) (*shared.NewsPage, string, error) {
	if q.Category == "" {
		q.Category = "notices"
	}
	section, ok := jwcSections[q.Category]
	if !ok {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	page, filter, err := shared.PageFilter(q.Query, q.Page)
	if err != nil {
		return nil, "", err
	}
	doc, target, err := c.jwcPage(ctx, section, page)
	if err != nil {
		return nil, "", err
	}
	list := shared.FirstClass(doc, "Newslist")
	if list == nil {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	base, _ := url.Parse(target)
	out := &shared.NewsPage{Category: q.Category, Page: page, URL: target, Items: []shared.NewsItem{}}
	if shared.FirstClass(doc, "p_next") != nil && page < 10000 {
		out.NextPage = new(page + 1)
	}
	seen := map[string]bool{}
	for n := range list.Descendants() {
		if n.Type != html.ElementNode || n.Data != "li" {
			continue
		}
		a := shared.FirstTag(shared.FirstClass(n, "wz"), "a")
		if a == nil {
			continue
		}
		id := jwcArticleID(base, shared.Attr(a, "href"))
		link := jwcArticleURL(id)
		if link == "" || seen[id] {
			continue
		}
		title := shared.PublicField(a)
		if title == "" {
			continue
		}
		seen[id] = true
		if !strings.Contains(shared.NormalizeSearch(title), filter) {
			continue
		}
		date := shared.FirstClass(n, "sj")
		raw := shared.PublicField(shared.FirstTag(date, "p")) + "." + shared.PublicField(shared.FirstTag(date, "h2"))
		out.Items = append(out.Items, shared.NewsItem{ID: id, Title: title, Date: shared.PublishedDate(raw), URL: link})
	}
	if len(seen) == 0 || len(seen) > 100 {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	return out, out.Text(), nil
}

func (c *Client) ReadJWCNotice(ctx context.Context, q JWCReadQuery) (*shared.NewsItem, string, error) {
	target := jwcArticleURL(q.ID)
	if target == "" {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	doc, err := c.HTML(ctx, target)
	if err != nil {
		return nil, "", err
	}
	head := shared.FirstClass(doc, "content-title")
	title := shared.PublicField(shared.FirstTag(head, "h3"))
	body := shared.FirstClass(doc, "v_news_content")
	if title == "" || body == nil {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	out := &shared.NewsItem{ID: q.ID, URL: target, Title: title, Body: shared.PlainTextNode(body, 12000)}
	date := jwcDate.FindString(shared.PublicField(shared.FirstTag(head, "i")))
	if _, err := time.Parse(time.DateOnly, date); err == nil {
		out.Date = date
	}
	seen := map[string]bool{}
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode || n.Data != "a" {
			continue
		}
		path := shared.Attr(n, "href")
		if !jwcAttachment.MatchString(path) || seen[path] {
			continue
		}
		if name := shared.PublicField(n); name != "" {
			seen[path] = true
			out.Attachments = append(out.Attachments, shared.DirectoryEntry{Name: name, URL: Site + path})
		}
		if len(out.Attachments) > 80 {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
	}
	if out.Body == "" {
		if len(out.Attachments) == 0 && shared.FirstTag(body, "img") == nil {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		out.Body = "此页没有可提取的文字，请查看原文图片或附件。"
	}
	text := fmt.Sprintf("%s  %s\n%s\n%s", out.Date, out.Title, target, out.Body)
	if len(out.Attachments) > 0 {
		text += "\n相关附件\n" + shared.FormatDirectory(out.Attachments)
	}
	return out, text, nil
}
