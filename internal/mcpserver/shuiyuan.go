package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shuiyuan"
)

func addShuiyuanTools(server *toolSet, client *shuiyuan.Client) {
	type shuiyuanTopicsIn struct {
		Category int `json:"category,omitempty" jsonschema:"水源分类编号"`
		Page     int `json:"page,omitempty" jsonschema:"从 1 开始的页码"`
	}
	type shuiyuanSearchIn struct {
		Query string `json:"query" jsonschema:"搜索关键词"`
		Page  int    `json:"page,omitempty" jsonschema:"从 1 开始的页码"`
	}
	type shuiyuanTopicIn struct {
		Topic int `json:"topic" jsonschema:"水源主题编号"`
		Page  int `json:"page,omitempty" jsonschema:"从 1 开始的页码"`
		Limit int `json:"limit,omitempty" jsonschema:"每页楼层数，最多 20"`
	}

	addTool(server, &mcp.Tool{
		Name:        "list_shuiyuan_categories",
		Title:       "水源 · 分类",
		Description: "列出有权访问的水源社区分类和编号。",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, DestructiveHint: boolPtr(false), OpenWorldHint: boolPtr(true)},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		data, text, err := client.ListShuiyuanCategories(ctx)
		if err != nil {
			res, _ := errResult(err)
			return res, nil, nil
		}
		return textResult(text), data, nil
	})

	addTool(server, &mcp.Tool{
		Name:        "list_shuiyuan_topics",
		Title:       "水源 · 最新主题",
		Description: "查看水源社区最新主题，可按分类编号筛选。",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, DestructiveHint: boolPtr(false), OpenWorldHint: boolPtr(true)},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in shuiyuanTopicsIn) (*mcp.CallToolResult, any, error) {
		data, text, err := client.ListShuiyuanTopics(ctx, in.Category, in.Page)
		if err != nil {
			res, _ := errResult(err)
			return res, nil, nil
		}
		return textResult(text), data, nil
	})

	addTool(server, &mcp.Tool{
		Name:        "search_shuiyuan_topics",
		Title:       "水源 · 搜索",
		Description: "搜索水源社区的主题和相关摘要。用结果 id 读取楼层。",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, DestructiveHint: boolPtr(false), OpenWorldHint: boolPtr(true)},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in shuiyuanSearchIn) (*mcp.CallToolResult, any, error) {
		data, text, err := client.SearchShuiyuanTopics(ctx, in.Query, in.Page)
		if err != nil {
			res, _ := errResult(err)
			return res, nil, nil
		}
		return textResult(text), data, nil
	})

	addTool(server, &mcp.Tool{
		Name:        "read_shuiyuan_topic",
		Title:       "水源 · 阅读主题",
		Description: "按主题编号分页读取正文和回复，默认每页 10 楼。只查看社区主题。",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, DestructiveHint: boolPtr(false), OpenWorldHint: boolPtr(true)},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in shuiyuanTopicIn) (*mcp.CallToolResult, any, error) {
		data, text, err := client.ReadShuiyuanTopic(ctx, in.Topic, in.Page, in.Limit)
		if err != nil {
			res, _ := errResult(err)
			return res, nil, nil
		}
		return textResult(text), data, nil
	})
}
