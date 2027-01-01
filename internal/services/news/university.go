package news

import (
	"context"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

type UniversityQuery struct {
	Section string `json:"section" jsonschema:"overview 学校简介，contacts 信息公开网列出的办学地点、邮编与总机。"`
}

type UniversityInfo struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url"`
}

func (c *Client) UniversityInfo(ctx context.Context, q UniversityQuery) (*UniversityInfo, string, error) {
	var info UniversityInfo
	switch q.Section {
	case "overview":
		info.Title, info.URL = "学校简介", mainSite+"/xxjj/index.html"
	case "contacts":
		info.Title, info.URL = "办学地点", "https://gk.sjtu.edu.cn/Data/List/bxdd"
	default:
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	doc, err := c.HTML(ctx, info.URL)
	if err != nil {
		return nil, "", err
	}
	if q.Section == "overview" {
		if shared.PublicField(shared.FirstClass(doc, "page-title")) == info.Title {
			info.Body = shared.PlainTextNode(shared.FirstClass(doc, "Article_content"), 12000)
		}
	} else {
		var entries []string
		for n := range doc.Descendants() {
			if n.Data != "p" {
				continue
			}
			s := shared.PlainTextNode(n, 500)
			if strings.Contains(s, "校区") && strings.Contains(s, "地址：") && strings.Contains(s, "邮编：") {
				entries = append(entries, strings.ReplaceAll(s, "\n\n", "\n"))
			}
		}
		info.Body = strings.Join(entries, "\n\n")
	}
	if info.Body == "" {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	return &info, info.Title + "\n" + info.URL + "\n" + info.Body, nil
}
