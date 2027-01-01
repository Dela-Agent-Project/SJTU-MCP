package graduate

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/html"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

const Site = "https://www.gs.sjtu.edu.cn"

var (
	graduateSections   = map[string]string{"all": "", "training": "/train", "degree": "/degree", "exchange": "/exchange/69", "career": "/xsjy", "work": "/work"}
	graduatePager      = regexp.MustCompile(`\bvar\s+total\s*=\s*'([0-9]{1,8})';\s*var\s+page\s*=\s*'([0-9]{1,5})';\s*var\s+limit\s*=\s*'([0-9]{1,3})';`)
	graduateID         = regexp.MustCompile(`^Z3M[A-Za-z0-9]{1,15}={0,2}$`)
	graduateAttachment = regexp.MustCompile(`^https://(?:contribute\.sjtu\.edu\.cn/storage/post|www\.gs\.sjtu\.edu\.cn/storage/gs/web/(?:cn/)?article)/[0-9]{4}/[0-9]{2}/[0-9a-fA-F]{32}\.(?:pdf|docx?|xlsx?|pptx?|zip)$`)
	graduateFormPath   = regexp.MustCompile(`^/storage/gs/web/(?:cn/)?file/[0-9]{4}/[0-9]{2}/[0-9a-fA-F]{32}\.(?:pdf|docx?|xlsx?|pptx?|rtf|zip|rar)$`)
)

type GraduateFormsQuery struct {
	Category string `json:"category,omitempty" jsonschema:"training 培养管理、degree 学位学科、exchange 国际交流、other 其他。默认 all 搜索四个栏目。"`
	Query    string `json:"query,omitempty" jsonschema:"在本机按栏目和文件名检索，空格分隔的词需全部匹配，如 学位 答辩。留空浏览目录。"`
	Page     *int   `json:"page,omitempty" jsonschema:"从 1 开始，每页 15 条。"`
}

func graduateHidden(n *html.Node) bool {
	for p := n; p != nil; p = p.Parent {
		if shared.HasAttr(p, "hidden") || p.Data == "template" || p.Data == "noscript" || p.Data == "svg" {
			return true
		}
	}
	return false
}

func (c *Client) SearchGraduateForms(ctx context.Context, q GraduateFormsQuery) (*shared.StudentGuidesPage, string, error) {
	number := 1
	if q.Page != nil {
		number = *q.Page
	}
	if number < 1 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	page, filter, err := shared.PageFilter(q.Query, number)
	if err != nil {
		return nil, "", err
	}
	if q.Category == "" {
		q.Category = "all"
	}
	var items []shared.StudentGuide
	for _, cat := range []struct{ key, label, path string }{
		{"training", "培养管理", "pygl"}, {"degree", "学位学科", "xwxk"}, {"exchange", "国际交流", "gjjl"}, {"other", "其他", "qt"},
	} {
		if q.Category != "all" && q.Category != cat.key {
			continue
		}
		doc, err := c.HTML(ctx, Site+"/xzzx/"+cat.path)
		if err != nil {
			return nil, "", err
		}
		body := shared.FirstClass(doc, "mce-content-body")
		if body == nil || graduateHidden(body) {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		// Each h3 labels only its next group of files. Keep the school's order.
		section := ""
		seen := map[string]bool{}
		for group := range body.ChildNodes() {
			if group.Type != html.ElementNode {
				continue
			}
			if group.Data == "h3" {
				section = shared.PublicField(group)
				continue
			}
			if group.Data != "div" || !slices.Contains(strings.Fields(shared.Attr(group, "class")), "download-list") || shared.HasAttr(group, "hidden") {
				continue
			}
			for a := range group.ChildNodes() {
				if a.Type != html.ElementNode || a.Data != "a" || !shared.HasAttr(a, "download") || shared.HasAttr(a, "hidden") {
					continue
				}
				path := strings.TrimPrefix(shared.Attr(a, "href"), Site)
				if !graduateFormPath.MatchString(path) || seen[path] {
					continue
				}
				titleNode := shared.FirstClass(a, "title")
				if graduateHidden(titleNode) {
					continue
				}
				title := shared.PublicField(titleNode)
				if section == "" || !strings.HasSuffix(strings.ToLower(title), path[strings.LastIndexByte(path, '.'):]) || len(seen) >= 300 {
					return nil, "", core.NewFailure(core.ErrResponse)
				}
				seen[path] = true
				label := cat.label
				if label != section {
					label += " / " + section
				}
				items = append(items, shared.StudentGuide{Source: "研究生院下载中心", Section: label, Title: title, URL: Site + path})
			}
			section = ""
		}
		if len(seen) == 0 {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
	}
	if len(items) == 0 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	out := &shared.StudentGuidesPage{Items: []shared.StudentGuide{}, Page: page, Note: "只列研究生院下载中心的文件链接。表格版本和适用要求请核对最新办事通知。"}
	return out.FilterGuides(items, strings.Fields(filter))
}

type GraduateQuery struct {
	Category string `json:"category,omitempty" jsonschema:"all 通知公告（默认）、training 培养信息、degree 学位学科、exchange 国际交流、career 学术就业、work 工作信息。"`
	Query    string `json:"query,omitempty" jsonschema:"在当前页的站内文章标题中筛选的关键词。"`
	Page     int    `json:"page,omitempty" jsonschema:"研究生院网站页码，从 1 开始。"`
}

type GraduateReadQuery struct {
	ID string `json:"id" jsonschema:"list_sjtu_graduate_notices 返回的原始编号，保留编号末尾的等号。"`
}

func (c *Client) GraduateNotices(ctx context.Context, q GraduateQuery) (*shared.NewsPage, string, error) {
	if q.Category == "" {
		q.Category = "all"
	}
	path, ok := graduateSections[q.Category]
	if !ok {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	page, filter, err := shared.PageFilter(q.Query, q.Page)
	if err != nil {
		return nil, "", err
	}
	link := Site + "/announcement" + path
	if page > 1 {
		link += "?page=" + strconv.Itoa(page) + "&current_label=announcement"
	}
	doc, err := c.HTML(ctx, link)
	if err != nil {
		return nil, "", err
	}
	// The site counts external posts too. Match the website's pages, even
	// when every post on a particular page points to a third-party site.
	var pager []string
	for n := range doc.Descendants() {
		if n.Type == html.ElementNode && n.Data == "script" {
			if pager = graduatePager.FindStringSubmatch(shared.NodeText(n)); pager != nil {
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
	root := shared.FirstClass(doc, "announcement-list")
	if root == nil {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	out := &shared.NewsPage{Category: q.Category, Page: page, URL: link, Items: []shared.NewsItem{}}
	if page*limit < total && page < 10000 {
		out.NextPage = new(page + 1)
	}
	rows := 0
	for n := range root.Descendants() {
		if n.Type != html.ElementNode || n.Data != "a" || !slices.Contains(strings.Fields(shared.Attr(n, "class")), "announcement-item") {
			continue
		}
		rows++
		href := strings.TrimPrefix(shared.Attr(n, "href"), Site)
		id, ok := strings.CutPrefix(href, "/post/detail/")
		if !ok {
			continue
		}
		title := shared.PublicField(shared.FirstClass(n, "title"))
		date := shared.PublishedDate(shared.PublicField(shared.FirstClass(n, "month")) + "." + shared.PublicField(shared.FirstClass(n, "day")))
		if !graduateID.MatchString(id) || title == "" || date == "" {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		if strings.Contains(shared.NormalizeSearch(title), filter) {
			out.Items = append(out.Items, shared.NewsItem{ID: id, Title: title, Date: date, URL: Site + href})
		}
	}
	if rows != min(limit, total-(page-1)*limit) {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	return out, "研究生院站内通知，目录中的外链和直连文件未列出。\n" + out.Text(), nil
}

// Keep empty cells visible in exam schedules. Flattening the original HTML
// as prose can otherwise shift courses to an earlier date.
func graduateTable(table *html.Node) string {
	const check = "此表含合并单元格、图片或复杂排版，请查看原表。"
	if shared.FirstTag(table, "table") != nil || shared.FirstTag(table, "img") != nil {
		return check
	}
	var rows []string
	cols := 0
	for tr := range table.Descendants() {
		if tr.Type != html.ElementNode || tr.Data != "tr" {
			continue
		}
		if shared.HasAttr(tr, "hidden") {
			return check
		}
		var cells []string
		for td := range tr.ChildNodes() {
			if td.Type != html.ElementNode || td.Data != "td" && td.Data != "th" {
				continue
			}
			if shared.HasAttr(td, "hidden") || shared.HasAttr(td, "rowspan") && shared.Attr(td, "rowspan") != "1" || shared.HasAttr(td, "colspan") && shared.Attr(td, "colspan") != "1" {
				return check
			}
			cell := shared.PublicField(td)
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

func (c *Client) ReadGraduateNotice(ctx context.Context, q GraduateReadQuery) (*shared.NewsItem, string, error) {
	if !graduateID.MatchString(q.ID) {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	link := Site + "/post/detail/" + q.ID
	doc, err := c.HTML(ctx, link)
	if err != nil {
		return nil, "", err
	}
	head, body := shared.FirstClass(doc, "article-title"), shared.FirstClass(doc, "mce-content-body")
	if head == nil || body == nil {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	title := shared.PublicField(shared.FirstTag(head, "h3"))
	date := shared.PublishedDate(shared.PublicField(shared.FirstClass(head, "article-otherBase")))
	if title == "" || date == "" {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	out := &shared.NewsItem{ID: q.ID, Title: title, Date: date, URL: link}
	seen := map[string]bool{}
	var tables []*html.Node
	for n := range body.Descendants() {
		if n.Type != html.ElementNode || n.Data != "table" && n.Data != "a" {
			continue
		}
		if graduateHidden(n) {
			continue
		}
		switch n.Data {
		case "table":
			tables = append(tables, n)
			if len(tables) > 40 {
				return nil, "", core.NewFailure(core.ErrResponse)
			}
		case "a":
			href := shared.Attr(n, "href")
			if strings.HasPrefix(href, "/storage/") {
				href = Site + href
			}
			if graduateAttachment.MatchString(href) && !seen[href] {
				if name := shared.PublicField(n); name != "" {
					seen[href] = true
					out.Attachments = append(out.Attachments, shared.DirectoryEntry{Name: name, URL: href})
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
	out.Body = shared.PlainTextNode(body, 12000)
	if shared.FirstTag(body, "img") != nil {
		out.Body = "原文含图片，请核对图中信息。\n" + out.Body
	}
	if out.Body == "" {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	text := fmt.Sprintf("%s  %s\n%s\n%s", out.Date, title, link, out.Body)
	if len(out.Attachments) > 0 {
		text += "\n相关附件\n" + shared.FormatDirectory(out.Attachments)
	}
	return out, text, nil
}
