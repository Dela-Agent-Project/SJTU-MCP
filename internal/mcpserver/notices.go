package mcpserver

import (
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/notices"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

func addNoticesTools(server *toolSet, public shared.Public) {
	client := &notices.Client{Public: public}
	addReadTool(server, "list_sjtu_recent_notices", "校园资讯 · 近期通知汇总",
		"合并学校通告、教务处、研究生院与后勤中心的公开站内通知首页。默认查含上海今天的近 7 天，按发布日期排序。关键词仅在本机筛选标题。只覆盖首页，unavailableSources 非空时须说明未查到的来源。请核对原文执行日期，不能由空结果断定没有通知。", client.ListRecentNotices)
}
