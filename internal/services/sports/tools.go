package sports

import "github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"

type Client struct{ shared.Public }

// Meta lists the tools offered by this service.
func Meta() shared.ServiceMeta {
	return shared.ServiceMeta{
		ID:    "sports",
		Group: "餐饮、运动与出行",
		Name:  "体育场馆",
		Tags:  "项目筛选 · 场馆目录 · 常规时段",
		Tools: []shared.ToolMeta{
			{Name: "list_sjtu_sports_types", Description: "查看各校区体育场馆平台提供的项目名称。"},
			{Name: "list_sjtu_sports_venues", Description: "查个人和专场活动目录、常规时段。余场需另查。"},
		},
	}
}
