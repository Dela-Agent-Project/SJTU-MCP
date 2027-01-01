package mcpserver

import (
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/sports"
)

func addSportsTools(server *toolSet, public shared.Public) {
	client := &sports.Client{Public: public}
	addReadTool(server, "list_sjtu_sports_types", "体育场馆 · 项目筛选项",
		"查体育场馆平台公布的项目名称，可按校区筛选。选项不代表该项目今天开放或有余场。", client.SportsTypes)
	addReadTool(server, "list_sjtu_sports_venues", "体育场馆 · 目录与常规时段",
		"查个人或专场活动场馆，按校区、项目、馆名筛选。项目名发送给场馆平台。若按项目查不到可改用馆名关键词。目录不提供实时余场或临时闭馆情况，不会预约。", client.SportsVenues)
}
