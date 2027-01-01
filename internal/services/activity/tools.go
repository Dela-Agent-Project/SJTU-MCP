package activity

import (
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

type Client struct{ account.Session }

// Meta lists the tools offered by this service.
func Meta() shared.ServiceMeta {
	return shared.ServiceMeta{
		ID: core.ServiceActivity, Group: "账号服务", Name: core.ServiceNames[core.ServiceActivity],
		Tags: "活动分类 · 热门 · 报名状态", Summary: "按类型、名额查活动和本人报名状态，仅在原页报名。",
		Tools: []shared.ToolMeta{
			{Name: "list_sjtu_activity_types", Description: "列出当前账号可以查询的活动类型和编号。"},
			{Name: "list_sjtu_activities", Description: "按类型列出活动，支持可报名和热门筛选，关键词只匹配当前页。"},
			{Name: "get_sjtu_activity", Description: "按编号查询活动安排、报名方式、名额与本人报名状态。"},
		},
	}
}
