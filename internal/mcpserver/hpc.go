package mcpserver

import (
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/hpc"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

func addHPCTools(server *toolSet, public shared.Public) {
	client := &hpc.Client{Public: public}
	addReadTool(server, "list_sjtu_hpc_partitions", "交我算 · 队列硬件",
		"从交我算官方计算系统表读取平台、队列、架构、硬件参数和节点数量。可按 GPU 型号等关键词在本机筛选。合列队列共用表中数量。手册不提供实时空闲量或账号权限。", client.ListHPCPartitions)
	addReadTool(server, "search_sjtu_hpc_docs", "交我算 · 超算平台手册",
		"从官方手册查账号开通、计算资源、文件传输、作业队列、软件使用和常见问题。仅在本机匹配栏目、篇名和小节标题，返回原文链接。无需登录，不连接计算节点。", client.SearchHPCDocs)
}
