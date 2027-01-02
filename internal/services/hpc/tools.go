package hpc

import "github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"

type Client struct{ shared.Public }

// Meta lists the tools offered by this service.
func Meta() shared.ServiceMeta {
	return shared.ServiceMeta{
		ID:    "hpc",
		Group: "软件与网络",
		Name:  "交我算",
		Tags:  "超算入门 · 计算作业 · 编程与软件",
		Tools: []shared.ToolMeta{
			{Name: "list_sjtu_hpc_partitions", Description: "查询交我算各平台队列的 CPU、GPU、内存和节点配置。"},
			{Name: "search_sjtu_hpc_docs", Description: "按栏目、篇名和小节查超算平台手册与常见问题。"},
		},
	}
}
