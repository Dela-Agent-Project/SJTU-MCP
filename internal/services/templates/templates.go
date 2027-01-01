package templates

import (
	"context"
	"net/url"
	"strings"

	"golang.org/x/net/html"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/graduate"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/jwc"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

type TemplatesQuery struct {
	Category string `json:"category,omitempty" jsonschema:"campus 校徽、PPT、Word 和名片，undergraduate 本科毕业设计，graduate 研究生学位论文，community 学生社区 LaTeX 示例。默认 all 查四类。"`
	Query    string `json:"query,omitempty" jsonschema:"在本机按类别和标题筛选，空格分隔的词需全部匹配。可查 开题、毕设、PPT、LaTeX 等。"`
	Page     *int   `json:"page,omitempty" jsonschema:"页码从 1 开始，每页 15 条。"`
}

// Only point to the relevant section. Some links underneath use plain HTTP
// or require a separate file-sharing step, neither of which belongs here.
func (c *Client) campusTemplates(ctx context.Context) ([]shared.StudentGuide, error) {
	const page = "https://vi.sjtu.edu.cn/index.php/articles/bulletin/13"
	doc, err := c.HTML(ctx, page)
	if err != nil {
		return nil, err
	}
	body := shared.FirstClass(doc, "content-area")
	if body == nil {
		return nil, core.NewFailure(core.ErrResponse)
	}
	titles := map[string]string{"校徽与标志": "校徽与标志", "PPT模板": "通用PPT模板", "WORD模板": "Word模板", "名片": "名片源文件"}
	var items []shared.StudentGuide
	for n := range body.ChildNodes() {
		if n.Type != html.ElementNode || n.Data != "h1" || shared.HasAttr(n, "hidden") {
			continue
		}
		name := shared.PublicField(n)
		if titles[name] == "" || shared.Attr(n, "id") != "_"+name {
			continue
		}
		link, _ := url.Parse(page)
		link.Fragment = "_" + name
		items = append(items, shared.StudentGuide{Source: "交大视觉形象识别系统", Section: "校园通用", Title: titles[name], URL: link.String()})
		delete(titles, name)
	}
	if len(titles) > 0 {
		return nil, core.NewFailure(core.ErrResponse)
	}
	return items, nil
}

func (c *Client) SearchTemplates(ctx context.Context, q TemplatesQuery) (*shared.StudentGuidesPage, string, error) {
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
	all := q.Category == "all"
	out := &shared.StudentGuidesPage{Items: []shared.StudentGuide{}, Page: page, Note: "只提供链接。校方文件请按学院当年通知选用。SJTUG 项目为社区示例。"}
	var items []shared.StudentGuide
	if all || q.Category == "campus" {
		items, err = c.campusTemplates(ctx)
		if err != nil {
			return nil, "", err
		}
	}
	// Read the official attachments each time. The date below belongs to the
	// notice and does not override a version/year printed in the file name.
	for _, cat := range []string{"graduate", "undergraduate"} {
		if !all && q.Category != cat {
			continue
		}
		var article *shared.NewsItem
		var source, section string
		if cat == "graduate" {
			source, section = "研究生院", "研究生学位论文（硕士、博士）"
			article, _, err = (&graduate.Client{Public: c.Public}).ReadGraduateNotice(ctx, graduate.GraduateReadQuery{ID: "Z3M2MjU"})
			items = append(items, shared.StudentGuide{Source: source, Section: section, Title: "博士、硕士学位论文撰写指南", URL: graduate.Site + "/post/detail/Z3MzNDA0"})
		} else {
			source, section = "教务处", "本科毕业设计（论文）"
			article, _, err = (&jwc.Client{Public: c.Public}).ReadJWCNotice(ctx, jwc.JWCReadQuery{ID: "info/1041/129191"})
		}
		if err != nil {
			return nil, "", err
		}
		if len(article.Attachments) == 0 || !strings.Contains(article.Title, "论文") {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		for _, a := range article.Attachments {
			items = append(items, shared.StudentGuide{Source: source, Section: section, Title: a.Name, URL: a.URL})
		}
		out.Note += "\n" + source + "原文 " + article.Date + " " + article.URL
	}
	if all || q.Category == "community" {
		items = append(items,
			shared.StudentGuide{Source: "SJTUG 社区", Section: "LaTeX", Title: "SJTUThesis 本科、硕士、博士学位论文示例模板", URL: "https://github.com/sjtug/SJTUThesis"},
			shared.StudentGuide{Source: "SJTUG 社区", Section: "LaTeX", Title: "SJTUBeamer 答辩与报告幻灯片模板", URL: "https://github.com/sjtug/SJTUBeamer"},
			shared.StudentGuide{Source: "SJTUG 社区", Section: "LaTeX", Title: "SJTUTeX 学位论文和课程论文文档类", URL: "https://github.com/sjtug/SJTUTeX"},
		)
	}
	if len(items) == 0 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	filter = strings.NewReplacer("毕设", "毕业设计", "模版", "模板").Replace(filter)
	return out.FilterGuides(items, strings.Fields(filter))
}
