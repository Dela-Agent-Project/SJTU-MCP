package campusmap

import "github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"

type Client struct{ shared.Public }

// Meta lists the tools offered by this service.
func Meta() shared.ServiceMeta {
	return shared.ServiceMeta{
		ID:    "map",
		Group: "餐饮、运动与出行",
		Name:  "校园地图",
		Tags:  "校区 · 教学楼 · 食堂 · 校门",
		Tools: []shared.ToolMeta{
			{Name: "search_sjtu_places", Description: "按校区搜索公开地点和设施。关键词会发给交大电子地图。"},
			{Name: "get_sjtu_place", Description: "按编号查看地址、常规开放时段或简介。临时变动请核对通知。"},
		},
	}
}
