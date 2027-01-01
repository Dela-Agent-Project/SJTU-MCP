package mcpserver

import (
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/hpc"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

func addHPCTools(server *toolSet, public shared.Public) {
	client := &hpc.Client{Public: public}
	addReadTool(server, "search_sjtu_hpc_docs", "交我算 · 超算平台手册",
		"从官方手册查账号开通、计算资源、文件传输、作业队列、软件使用和常见问题。仅在本机匹配栏目、篇名和小节标题，返回原文链接。无需登录，不连接计算节点。", client.SearchHPCDocs)
}
