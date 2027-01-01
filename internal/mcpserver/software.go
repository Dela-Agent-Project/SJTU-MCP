package mcpserver

import (
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/software"
)

func addSoftwareTools(server *toolSet, public shared.Public) {
	client := &software.Client{Public: public}
	addReadTool(server, "list_sjtu_software", "正版软件 · 校园软件目录",
		"按软件名称、简介或类别在本机筛选交大正版软件授权中心目录。收录不等于本人拥有使用许可。用返回的 id 调用 get_sjtu_software 核对页面标注。", client.ListSoftware)
	addReadTool(server, "get_sjtu_software", "正版软件 · 系统与授权说明",
		"查校方软件页明确列出的支持系统、版本、授权方式关键词和帮助栏目。缺失字段请查原页，实际使用条件以校方为准。只查询，不下载、安装或激活软件。", client.SoftwareDetail)
}
