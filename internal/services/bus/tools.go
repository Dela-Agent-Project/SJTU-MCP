package bus

import "github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"

type Client struct{ shared.Public }

// Meta lists the tools offered by this service.
func Meta() shared.ServiceMeta {
	return shared.ServiceMeta{
		ID:    "bus",
		Group: "餐饮、运动与出行",
		Name:  "校园交通",
		Tags:  "巴士站点 · 通勤时刻 · 班车指南",
		Tools: []shared.ToolMeta{
			{Name: "list_sjtu_bus_stops", Description: "按方向和站名查闵行校园巴士站点与站序。"},
			{Name: "get_sjtu_bus_routes", Description: "按闵行校园巴士两站查路线、方向、站数和途经站。"},
			{Name: "get_sjtu_bus_timetable", Description: "查闵行校园巴士各站时刻表和执行日期，实际到站以现场为准。"},
			{Name: "get_sjtu_commute_timetable", Description: "查徐汇与闵行间的校车时刻表和当日通勤班车参考表。"},
			{Name: "get_sjtu_shuttle_guide", Description: "查跨校区班车乘车说明和后勤发布的校车时刻表原图。"},
		},
	}
}
