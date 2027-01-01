package dining

import "github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"

type Client struct{ shared.Public }

// Meta lists the tools offered by this service.
func Meta() shared.ServiceMeta {
	return shared.ServiceMeta{
		ID:    "dining",
		Group: "餐饮、运动与出行",
		Name:  "校园餐饮",
		Tags:  "楼层与档口 · 分区餐次 · 就餐指数",
		Tools: []shared.ToolMeta{
			{Name: "list_sjtu_canteens", Description: "按校区或名称查食堂目录和餐厅编号。"},
			{Name: "get_sjtu_dining_index", Description: "查食堂分区的餐次、就餐指数及统计时间，过期时不显示指数。"},
			{Name: "compare_sjtu_dining_indices", Description: "比较 2 至 4 家食堂的分区就餐指数和统计时间。至少两家有当前指数时列出指数最低的分区（含并列）。"},
			{Name: "search_sjtu_dining_guide", Description: "在后勤指南里查各食堂的楼层、档口和常规时段，附指南发布日期。"},
		},
	}
}
