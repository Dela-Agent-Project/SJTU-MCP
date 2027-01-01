package mcpserver

import (
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/mirrors"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

func addMirrorsTools(server *toolSet, public shared.Public) {
	client := &mirrors.Client{Public: public}
	addReadTool(server, "search_sjtu_mirrors", "开源镜像 · 同步状态与使用帮助",
		"查交大 Linux 用户组镜像的同步状态、上次成功时间及配置帮助链接。只有帮助的项目会标记无同步记录。同步成功不代表当前能访问。只查询，不修改软件源或执行命令。", client.SearchMirrors)
}
