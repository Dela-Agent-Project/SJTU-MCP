package mcpserver

import (
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/logistics"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

func addLogisticsTools(server *toolSet, public shared.Public) {
	client := &logistics.Client{Public: public}
	addReadTool(server, "search_sjtu_logistics_notices", "智慧后勤 · 通知公告",
		"向后勤中心发送标题关键词查校园巴士、通勤班车、假期服务等通知。日期只筛选当前页的发布日期。只返回公开通知的标题、日期、编号和原文入口，具体执行时间请打开原文。", client.SearchLogisticsNotices)
}
