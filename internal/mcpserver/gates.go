package mcpserver

import (
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/gates"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

func addGatesTools(server *toolSet, public shared.Public) {
	client := &gates.Client{Public: public}
	addReadTool(server, "list_sjtu_gates", "校门通行 · 开放安排",
		"按校区、门名或地址查关闭标记、行人和非机动车时段、机动车时段和限行说明。closed 为 false 仍须核对时段和进出方向，不能据此判定实时通行或个人入校资格。", client.ListGates)
}
