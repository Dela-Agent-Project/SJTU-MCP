package templates

import "github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"

type Client struct{ shared.Public }

// Meta lists the tools offered by this service.
func Meta() shared.ServiceMeta {
	return shared.ServiceMeta{
		ID:    "templates",
		Group: "教学与资讯",
		Name:  "交大模板",
		Tags:  "通用 PPT 与 Word · 毕设 · 学位论文",
		Tools: []shared.ToolMeta{
			{Name: "search_sjtu_templates", Description: "查校方公布的常用模板和写作资料，另列 SJTUG 社区 LaTeX 示例。"},
		},
	}
}
