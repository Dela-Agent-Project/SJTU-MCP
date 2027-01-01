package directory

import "github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"

// Meta describes the standalone directory tab.
func Meta() shared.ServiceMeta {
	return shared.ServiceMeta{
		ID: "directory", Group: "校园网址", Name: "校园网址", Tags: "分类 · 站名 · 用途",
		Tools: []shared.ToolMeta{{Name: "search_sjtu_services", Description: "在本机搜索校园网站和学生社区，返回名称、分类与原文入口。"}},
	}
}
