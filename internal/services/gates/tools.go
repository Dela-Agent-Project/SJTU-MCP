package gates

import "github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"

type Client struct{ shared.Public }

// Meta lists the tools offered by this service.
func Meta() shared.ServiceMeta {
	return shared.ServiceMeta{
		ID:    "gates",
		Group: "餐饮、运动与出行",
		Name:  "校门通行",
		Tags:  "校门地址 · 开放时段 · 车辆限制",
		Tools: []shared.ToolMeta{
			{Name: "list_sjtu_gates", Description: "按校区、门名或地址查通行安排和校方限制说明。"},
		},
	}
}
