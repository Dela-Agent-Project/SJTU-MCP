package services

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/html"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

const graduateSite = "https://www.gs.sjtu.edu.cn"

var (
	graduateSections   = map[string]string{"all": "", "training": "/train", "degree": "/degree", "exchange": "/exchange/69", "career": "/xsjy", "work": "/work"}
	graduatePager      = regexp.MustCompile(`\bvar\s+total\s*=\s*'([0-9]{1,8})';\s*var\s+page\s*=\s*'([0-9]{1,5})';\s*var\s+limit\s*=\s*'([0-9]{1,3})';`)
	graduateID         = regexp.MustCompile(`^Z3M[A-Za-z0-9]{1,15}={0,2}$`)
	graduateAttachment = regexp.MustCompile(`^https://(?:contribute\.sjtu\.edu\.cn/storage/post|www\.gs\.sjtu\.edu\.cn/storage/gs/web/article)/[0-9]{4}/[0-9]{2}/[0-9a-fA-F]{32}\.(?:pdf|docx?|xlsx?|pptx?|zip)$`)
)

type GraduateQuery struct {
	Category string `json:"category,omitempty" jsonschema:"all 通知公告（默认）、training 培养信息、degree 学位学科、exchange 国际交流、career 学术就业、work 工作信息。"`
	Query    string `json:"query,omitempty" jsonschema:"在当前页的站内文章标题中筛选的关键词。"`
	Page     int    `json:"page,omitempty" jsonschema:"研究生院网站页码，从 1 开始。"`
}

type GraduateReadQuery struct {
	ID string `json:"id" jsonschema:"list_sjtu_graduate_notices 返回的原始编号，保留编号末尾的等号。"`
}

func (c *Client) GraduateNotices(ctx context.Context, q GraduateQuery) (*NewsPage, string, error) {
	if q.Category == "" {
		q.Category = "all"
	}
	path, ok := graduateSections[q.Category]
	if !ok {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	page, filter, err := pageFilter(q.Query, q.Page)
	if err != nil {
		return nil, "", err
	}
	link := graduateSite + "/announcement" + path
	if page > 1 {
		link += "?page=" + strconv.Itoa(page) + "&current_label=announcement"
	}
	doc, err := c.publicHTML(ctx, link)
	if err != nil {
		return nil, "", err
	}
	// The site counts external posts too. Match the website's pages, even
	// when every post on a particular page points to a third-party site.
	var pager []string
	for n := range doc.Descendants() {
		if n.Type == html.ElementNode && n.Data == "script" {
			if pager = graduatePager.FindStringSubmatch(nodeText(n)); pager != nil {
				break
			}
		}
	}
	if pager == nil || pager[2] != strconv.Itoa(page) {
		return nil, "", core.NewFailure(core.ErrPagination)
	}
	total, _ := strconv.Atoi(pager[1])
	limit, _ := strconv.Atoi(pager[3])
	if limit < 1 || limit > 100 {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	if page > 1 && (page-1)*limit >= total {
		return nil, "", core.NewFailure(core.ErrNotFound)
	}
	root := firstClass(doc, "announcement-list")
	if root == nil {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	out := &NewsPage{Category: q.Category, Page: page, URL: link, Items: []NewsItem{}}
	if page*limit < total && page < 10000 {
		out.NextPage = new(page + 1)
	}
	rows := 0
	for n := range root.Descendants() {
		if n.Type != html.ElementNode || n.Data != "a" || !slices.Contains(strings.Fields(attr(n, "class")), "announcement-item") {
			continue
		}
		rows++
		href := strings.TrimPrefix(attr(n, "href"), graduateSite)
		id, ok := strings.CutPrefix(href, "/post/detail/")
		if !ok {
			continue
		}
		title := publicField(firstClass(n, "title"))
		date := publishedDate(publicField(firstClass(n, "month")) + "." + publicField(firstClass(n, "day")))
		if !graduateID.MatchString(id) || title == "" || date == "" {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		if strings.Contains(NormalizeSearch(title), filter) {
			out.Items = append(out.Items, NewsItem{ID: id, Title: title, Date: date, URL: graduateSite + href})
		}
	}
	if rows != min(limit, total-(page-1)*limit) {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	return out, "研究生院站内通知，目录中的外链和直连文件未列出。\n" + out.text(), nil
}

// Keep empty cells visible in exam schedules. Flattening the original HTML
// as prose can otherwise shift courses to an earlier date.
func graduateTable(table *html.Node) string {
	const check = "此表含合并单元格、图片或复杂排版，请查看原表。"
	if firstTag(table, "table") != nil || firstTag(table, "img") != nil {
		return check
	}
	var rows []string
	cols := 0
	for tr := range table.Descendants() {
		if tr.Type != html.ElementNode || tr.Data != "tr" {
			continue
		}
		if hasAttr(tr, "hidden") {
			return check
		}
		var cells []string
		for td := range tr.ChildNodes() {
			if td.Type != html.ElementNode || td.Data != "td" && td.Data != "th" {
				continue
			}
			if hasAttr(td, "hidden") || hasAttr(td, "rowspan") && attr(td, "rowspan") != "1" || hasAttr(td, "colspan") && attr(td, "colspan") != "1" {
				return check
			}
			cell := publicField(td)
			if cell == "" {
				cell = "（空）"
			}
			cells = append(cells, strings.ReplaceAll(cell, "｜", "|"))
		}
		if len(cells) == 0 || cols != 0 && len(cells) != cols {
			return check
		}
		cols = len(cells)
		rows = append(rows, strings.Join(cells, " ｜ "))
	}
	if len(rows) == 0 {
		return check
	}
	return strings.Join(rows, "\n") + "\n表格信息请核对原文，个人考试以本人考试安排为准。"
}

func (c *Client) ReadGraduateNotice(ctx context.Context, q GraduateReadQuery) (*NewsItem, string, error) {
	if !graduateID.MatchString(q.ID) {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	link := graduateSite + "/post/detail/" + q.ID
	doc, err := c.publicHTML(ctx, link)
	if err != nil {
		return nil, "", err
	}
	head, body := firstClass(doc, "article-title"), firstClass(doc, "mce-content-body")
	if head == nil || body == nil {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	title := publicField(firstTag(head, "h3"))
	date := publishedDate(publicField(firstClass(head, "article-otherBase")))
	if title == "" || date == "" {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	out := &NewsItem{ID: q.ID, Title: title, Date: date, URL: link}
	seen := map[string]bool{}
	var tables []*html.Node
visible:
	for n := range body.Descendants() {
		if n.Type != html.ElementNode || n.Data != "table" && n.Data != "a" {
			continue
		}
		for p := n; p != nil; p = p.Parent {
			if hasAttr(p, "hidden") || p.Data == "template" || p.Data == "noscript" || p.Data == "svg" {
				continue visible
			}
		}
		switch n.Data {
		case "table":
			tables = append(tables, n)
			if len(tables) > 40 {
				return nil, "", core.NewFailure(core.ErrResponse)
			}
		case "a":
			href := attr(n, "href")
			if strings.HasPrefix(href, "/storage/") {
				href = graduateSite + href
			}
			if graduateAttachment.MatchString(href) && !seen[href] {
				if name := publicField(n); name != "" {
					seen[href] = true
					out.Attachments = append(out.Attachments, DirectoryEntry{Name: name, URL: href})
				}
				if len(out.Attachments) > 80 {
					return nil, "", core.NewFailure(core.ErrResponse)
				}
			}
		}
	}
	for _, table := range tables {
		table.Parent.InsertBefore(&html.Node{Type: html.TextNode, Data: "\n" + graduateTable(table) + "\n"}, table)
		table.Parent.RemoveChild(table)
	}
	out.Body = plainTextNode(body, 12000)
	if firstTag(body, "img") != nil {
		out.Body = "原文含图片，请核对图中信息。\n" + out.Body
	}
	if out.Body == "" {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	text := fmt.Sprintf("%s  %s\n%s\n%s", out.Date, title, link, out.Body)
	if len(out.Attachments) > 0 {
		text += "\n相关附件\n" + FormatDirectory(out.Attachments)
	}
	return out, text, nil
}
