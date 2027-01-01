package software

import "github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"

type Client struct{ shared.Public }

// Meta lists the tools offered by this service.
func Meta() shared.ServiceMeta {
	return shared.ServiceMeta{
		ID:    "software",
		Group: "软件与网络",
		Name:  "正版软件",
		Tags:  "软件目录 · 支持系统 · 授权说明",
		Tools: []shared.ToolMeta{
			{Name: "list_sjtu_software", Description: "按分类、名称和简介查校方正版软件目录。"},
			{Name: "get_sjtu_software", Description: "查看页面标注的系统、版本、授权关键词和帮助栏目。"},
		},
	}
}
