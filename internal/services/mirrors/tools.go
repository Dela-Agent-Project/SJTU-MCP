package mirrors

import "github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"

type Client struct{ shared.Public }

// Meta lists the tools offered by this service.
func Meta() shared.ServiceMeta {
	return shared.ServiceMeta{
		ID:    "mirrors",
		Group: "软件与网络",
		Name:  "开源镜像",
		Tags:  "镜像目录 · 同步状态 · 使用帮助",
		Tools: []shared.ToolMeta{
			{Name: "search_sjtu_mirrors", Description: "查镜像上次成功时间和配置帮助链接，不修改软件源。"},
		},
	}
}
