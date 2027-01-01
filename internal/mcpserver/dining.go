package mcpserver

import (
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/dining"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

func addDiningTools(server *toolSet, public shared.Public) {
	client := &dining.Client{Public: public}
	addReadTool(server, "list_sjtu_canteens", "校园餐饮 · 餐厅目录",
		"按校区或名称查交大生活就餐指数覆盖的餐厅。餐厅可能同名，按校区选 id 后用 get_sjtu_dining_index 查看餐次和分区指数。", client.ListCanteens)
	addReadTool(server, "get_sjtu_dining_index", "校园餐饮 · 就餐指数",
		"按餐厅编号查看各楼层分区、供餐餐次和带时间戳的就餐指数。仅显示当前供餐时段 10 分钟内的统计，缺失不等于零。不能据此推算空座数。", client.DiningIndex)
	addReadTool(server, "compare_sjtu_dining_indices", "校园餐饮 · 多餐厅对比",
		"用 list_sjtu_canteens 的 2 至 4 个不同编号比较各餐厅分区的就餐指数。按输入顺序展示，核对餐次和统计时间，缺失不等于零。读取失败的餐厅在 unavailable 中单列。不能推算空座数。至少两家有当前指数时列出指数最低的分区（含并列）。", client.CompareDiningIndices)
	addReadTool(server, "search_sjtu_dining_guide", "校园餐饮 · 楼层与档口",
		"按校区、食堂、面馆等关键词查校方后勤就餐指南，按餐厅保留楼层、档口和常规时段。留意发布日期，实际营业和假期安排需再核实。", client.SearchDiningGuide)
}
