package hpc

import (
	"context"
	"fmt"
	"strings"

	"golang.org/x/net/html"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

const computeSystems = hpcDocs + "system/computesystem.html"

type HPCPartitionsQuery struct {
	Query string `json:"query,omitempty" jsonschema:"在本机按平台、队列名、架构或硬件关键词筛选，空格分隔的词需全部匹配。"`
}

type HPCPartition struct {
	Platform       string `json:"platform"`
	Queue          string `json:"queue"`
	Architecture   string `json:"architecture,omitempty"`
	Specifications string `json:"specifications"`
	Nodes          string `json:"nodes"`
}

type HPCPartitions struct {
	Items []HPCPartition `json:"items"`
	Note  string         `json:"note"`
	URL   string         `json:"url"`
}

// The AI platform omits the architecture column. Preserve grouped names and
// units verbatim: a node count for debug/small/cpu is not a count per queue.
func partitionRows(table *html.Node, platform string) ([]HPCPartition, error) {
	var items []HPCPartition
	columns := 0
	for row := range table.Descendants() {
		if row.Type != html.ElementNode || row.Data != "tr" {
			continue
		}
		var fields []string
		for cell := range row.ChildNodes() {
			if cell.Type != html.ElementNode || cell.Data != "td" && cell.Data != "th" {
				continue
			}
			field := strings.Join(strings.Fields(shared.PlainTextNode(cell, 1000)), " ")
			if field == "" || shared.HasAttr(cell, "colspan") || shared.HasAttr(cell, "rowspan") {
				return nil, core.NewFailure(core.ErrResponse)
			}
			fields = append(fields, field)
		}
		if columns == 0 {
			switch strings.Join(fields, "|") {
			case "队列|架构|参数|节点数量", "队列|参数|节点数量":
				columns = len(fields)
			default:
				return nil, core.NewFailure(core.ErrResponse)
			}
			continue
		}
		if len(fields) != columns || len(items) >= 100 {
			return nil, core.NewFailure(core.ErrResponse)
		}
		item := HPCPartition{Platform: platform, Queue: fields[0], Specifications: fields[columns-2], Nodes: fields[columns-1]}
		if columns == 4 {
			item.Architecture = fields[1]
		}
		items = append(items, item)
	}
	if len(items) == 0 {
		return nil, core.NewFailure(core.ErrResponse)
	}
	return items, nil
}

func (c *Client) ListHPCPartitions(ctx context.Context, q HPCPartitionsQuery) (*HPCPartitions, string, error) {
	_, filter, err := shared.PageFilter(q.Query, 1)
	if err != nil {
		return nil, "", err
	}
	doc, err := c.HTML(ctx, computeSystems)
	if err != nil {
		return nil, "", err
	}
	result := &HPCPartitions{Items: []HPCPartition{}, Note: "手册列出硬件配置和节点总数，合列的队列共用一行。实时空闲量和账号权限请在平台查询。", URL: computeSystems}
	terms := strings.Fields(filter)
	found := false
	platform := ""
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch n.Data {
		case "h2":
			platform = strings.TrimSpace(strings.TrimSuffix(shared.PublicField(n), "¶"))
		case "table":
			if !strings.HasSuffix(platform, "平台") {
				continue
			}
			rows, err := partitionRows(n, platform)
			if err != nil {
				return nil, "", err
			}
			found = true
			for _, it := range rows {
				key := shared.NormalizeSearch(strings.Join([]string{platform, it.Queue, it.Architecture, it.Specifications}, " "))
				match := true
				for _, word := range terms {
					if !strings.Contains(key, word) {
						match = false
						break
					}
				}
				if match {
					result.Items = append(result.Items, it)
				}
			}
			platform = ""
		}
	}
	if !found {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	text := shared.FormatRows(result.Items, nil, func(it HPCPartition) string {
		label := strings.TrimSpace(it.Queue + "  " + it.Architecture)
		return fmt.Sprintf("%s  %s  节点 %s\n%s", it.Platform, label, it.Nodes, it.Specifications)
	})
	return result, text + "\n" + result.Note + "\n" + result.URL, nil
}
