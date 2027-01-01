package guides

import (
	"context"
	"regexp"
	"strings"

	"golang.org/x/net/html"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

const (
	studentWiki   = "https://sjtu.wiki"
	studentManual = "https://survivesjtu.gitbook.io/survivesjtumanual"
)

var wikiPath = regexp.MustCompile(`^/[A-Za-z0-9_-]+(?:/[A-Za-z0-9_-]+)+$`)
var manualLink = regexp.MustCompile(`^- \[([^\]\r\n]{1,150})\]\(` + regexp.QuoteMeta(studentManual) + `/([A-Za-z0-9_-]+(?:/[A-Za-z0-9_-]+)*)(\.md|/llms\.txt)\)`)

type StudentGuidesQuery struct {
	Query  string `json:"query,omitempty" jsonschema:"在本机按目录标题和上级栏目筛选，空格分隔的词需全部匹配。例如 本科生 选课。留空浏览目录。"`
	Source string `json:"source,omitempty" jsonschema:"wiki 查 SJTU Wiki，manual 查《上海交通大学生存手册》。留空查两者。"`
	Page   *int   `json:"page,omitempty" jsonschema:"页码从 1 开始，每页 15 条。"`
}

func (c *Client) studentWikiIndex(ctx context.Context) ([]shared.StudentGuide, error) {
	doc, err := c.HTML(ctx, studentWiki+"/navigation")
	if err != nil {
		return nil, err
	}
	sidebar := shared.FirstClass(doc, "VPSidebar")
	if sidebar == nil {
		return nil, core.NewFailure(core.ErrResponse)
	}
	sections := map[string]string{}
	seen := map[string]bool{}
	var items []shared.StudentGuide
	for a := range sidebar.Descendants() {
		if a.Type != html.ElementNode || a.Data != "a" {
			continue
		}
		path := shared.Attr(a, "href")
		if len(path) > 250 || !wikiPath.MatchString(path) || seen[path] {
			continue
		}
		seen[path] = true
		title := shared.PublicField(a)
		if title == "" || len(items) >= 500 {
			return nil, core.NewFailure(core.ErrResponse)
		}
		parent := path[:strings.LastIndex(path, "/")]
		section := sections[parent]
		if strings.HasSuffix(path, "/index") {
			section = sections[parent[:strings.LastIndex(parent, "/")]]
			sections[parent] = strings.TrimSpace(section + " " + title)
		}
		items = append(items, shared.StudentGuide{Source: "SJTU Wiki", Section: section, Title: title, URL: studentWiki + path})
	}
	if len(items) == 0 {
		return nil, core.NewFailure(core.ErrResponse)
	}
	return items, nil
}

func (c *Client) studentManualIndex(ctx context.Context) ([]shared.StudentGuide, error) {
	body, err := c.Get(ctx, studentManual+"/llms.txt")
	if err != nil {
		return nil, err
	}
	var items []shared.StudentGuide
	sections := map[string]string{}
	for line := range strings.SplitSeq(string(body), "\n") {
		m := manualLink.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil || m[2] == "readme" || len(m[2]) > 300 || sections[m[2]] != "" {
			continue
		}
		title, path := shared.CleanField(m[1]), m[2]
		section := ""
		if idx := strings.LastIndex(path, "/"); idx >= 0 {
			section = sections[path[:idx]]
		}
		if title == "" || len(sections) >= 500 {
			return nil, core.NewFailure(core.ErrResponse)
		}
		// A placeholder can have published children. Keep its title for
		// matching, but do not offer the placeholder itself as an article.
		sections[path] = strings.TrimSpace(section + " " + title)
		if m[3] == "/llms.txt" || strings.Contains(shared.NormalizeSearch(title), "todo") {
			continue
		}
		items = append(items, shared.StudentGuide{Source: "交大生存手册", Section: section, Title: title, URL: studentManual + "/" + path})
	}
	if len(items) == 0 {
		return nil, core.NewFailure(core.ErrResponse)
	}
	return items, nil
}

func (c *Client) SearchStudentGuides(ctx context.Context, q StudentGuidesQuery) (*shared.StudentGuidesPage, string, error) {
	page := 1
	if q.Page != nil {
		page = *q.Page
	}
	if page < 1 || (q.Source != "" && q.Source != "wiki" && q.Source != "manual") {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	page, filter, err := shared.PageFilter(q.Query, page)
	if err != nil {
		return nil, "", err
	}
	out := &shared.StudentGuidesPage{Items: []shared.StudentGuide{}, Page: page, Note: "两份资料由学生社区维护，仅搜索目录。经验可能过时，政策和日期请核对校方最新通知。"}
	var items []shared.StudentGuide
	if q.Source != "manual" {
		items, err = c.studentWikiIndex(ctx)
		if err != nil {
			if q.Source == "wiki" || ctx.Err() != nil {
				return nil, "", err
			}
			out.Note += " 本次无法读取 SJTU Wiki。多页结果可能变化，请指定 source=manual 从第 1 页重查。"
		}
	}
	if q.Source != "wiki" {
		manual, err := c.studentManualIndex(ctx)
		if err != nil {
			if len(items) == 0 || ctx.Err() != nil {
				return nil, "", err
			}
			out.Note += " 本次无法读取交大生存手册。多页结果可能变化，请指定 source=wiki 从第 1 页重查。"
		}
		items = append(items, manual...)
	}
	return out.FilterGuides(items, strings.Fields(filter))
}
