package hpc

import (
	"bytes"
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

const hpcDocs = "https://docs.hpc.sjtu.edu.cn/"

var (
	hpcPath   = regexp.MustCompile(`^(?:[a-zA-Z0-9_-]+/)*[a-zA-Z0-9_-]+\.html$`)
	hpcAnchor = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,200}$`)
	hpcTopics = map[string]string{
		"start": "入门与手册", "accounts": "账号", "login": "登录", "system": "计算与存储",
		"job": "作业与队列", "transport": "数据传输", "studio": "可视化平台",
		"app": "软件与编程", "container": "容器", "faq": "常见问题",
	}
)

type HPCQuery struct {
	Query string `json:"query,omitempty" jsonschema:"在本机搜索手册的栏目、篇名和小节标题，空格分隔的词需同时命中。省略浏览篇名。"`
	Topic string `json:"topic,omitempty" jsonschema:"start 入门、accounts 账号、login 登录、system 计算与存储、job 作业与队列、transport 数据传输、studio 可视化平台、app 软件、container 容器、faq 常见问题。省略查全部。"`
	Page  *int   `json:"page,omitempty" jsonschema:"页码从 1 开始，每页 15 项。"`
}

func (c *Client) SearchHPCDocs(ctx context.Context, q HPCQuery) (*shared.StudentGuidesPage, string, error) {
	page := 1
	if q.Page != nil {
		page = *q.Page
	}
	if page < 1 || q.Topic != "" && hpcTopics[q.Topic] == "" {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	page, filter, err := shared.PageFilter(q.Query, page)
	if err != nil {
		return nil, "", err
	}
	body, err := c.Get(ctx, hpcDocs+"searchindex.js")
	if err != nil {
		return nil, "", err
	}

	// The site's Sphinx theme supplies relative docurls and section anchors.
	// Parse only the JSON envelope. Never run the site's JavaScript.
	body = bytes.TrimSuffix(bytes.TrimSpace(body), []byte(";"))
	body, ok := bytes.CutPrefix(body, []byte("Search.setIndex("))
	if !ok {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	body, ok = bytes.CutSuffix(body, []byte(")"))
	var idx struct {
		URLs     []string                       `json:"docurls"`
		Titles   []string                       `json:"titles"`
		Sections map[string][][]json.RawMessage `json:"alltitles"`
	}
	if !ok || json.Unmarshal(body, &idx) != nil || len(idx.URLs) == 0 || len(idx.URLs) > 3000 || len(idx.URLs) != len(idx.Titles) || len(idx.Sections) == 0 || len(idx.Sections) > 20000 {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	terms := strings.Fields(filter)
	pages := make([]shared.StudentGuide, len(idx.URLs))
	// Put exact titles first and keep the much larger software catalog
	// from burying the general cluster guides.
	var exact, guides, software []shared.StudentGuide
	seen := map[string]bool{}
	for i, path := range idx.URLs {
		title := shared.CleanField(idx.Titles[i])
		if title == "" || len(path) > 350 || !hpcPath.MatchString(path) || seen[path] {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		seen[path] = true
		key, _, _ := strings.Cut(path, "/")
		switch key {
		case "index.html", "en", "quickstart", "download":
			key = "start"
		}
		topic := hpcTopics[key]
		if topic == "" {
			topic = "其他"
		}
		if q.Topic != "" && key != q.Topic {
			continue
		}
		pages[i] = shared.StudentGuide{Source: "交我算", Section: topic, Title: title, URL: hpcDocs + path}
		switch {
		case shared.NormalizeSearch(title) == filter:
			exact = append(exact, pages[i])
		case key == "app":
			software = append(software, pages[i])
		default:
			guides = append(guides, pages[i])
		}
	}
	items := slices.Concat(exact, guides, software)
	if len(terms) > 0 {
		// A matched article already links to all its sections. Include a
		// section separately only when it adds a more specific match.
		articleMatches := make([]bool, len(pages))
		for i, doc := range pages {
			articleMatches[i] = doc.URL == "" || doc.Matches(terms)
		}
		headings := make([]string, 0, len(idx.Sections))
		for name := range idx.Sections {
			headings = append(headings, name)
		}
		slices.Sort(headings)
		count := 0
		for _, name := range headings {
			title := shared.CleanField(name)
			if title == "" {
				return nil, "", core.NewFailure(core.ErrResponse)
			}
			for _, pair := range idx.Sections[name] {
				count++
				var id *int
				var anchor *string
				if count > 40000 || len(pair) != 2 || json.Unmarshal(pair[0], &id) != nil || id == nil || *id < 0 || *id >= len(pages) || json.Unmarshal(pair[1], &anchor) != nil {
					return nil, "", core.NewFailure(core.ErrResponse)
				}
				if anchor == nil {
					continue
				}
				if !hpcAnchor.MatchString(*anchor) {
					return nil, "", core.NewFailure(core.ErrResponse)
				}
				if articleMatches[*id] {
					continue
				}
				doc := pages[*id]
				link := doc.URL + "#" + *anchor
				if seen[link] {
					continue
				}
				seen[link] = true
				section := doc.Section
				if section != doc.Title {
					section += " · " + doc.Title
				}
				items = append(items, shared.StudentGuide{Source: doc.Source, Section: section, Title: title, URL: link})
			}
		}
	}
	out := &shared.StudentGuidesPage{Items: []shared.StudentGuide{}, Page: page, Note: "仅查交我算平台用户手册目录。使用条件、软件版本和资源限制请核对原文。"}
	return out.FilterGuides(items, terms)
}
