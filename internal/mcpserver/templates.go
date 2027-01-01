package mcpserver

import (
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/templates"
)

func addTemplatesTools(server *toolSet, public shared.Public) {
	client := &templates.Client{Public: public}
	addReadTool(server, "search_sjtu_templates", "交大模板 · 演示与论文",
		"找交大通用 PPT、Word、校徽、本科毕业设计材料、研究生学位论文模板和 SJTUG 社区 LaTeX 示例。按类别和标题在本机筛选。只提供链接，版本需核对院系要求。", client.SearchTemplates)
}
