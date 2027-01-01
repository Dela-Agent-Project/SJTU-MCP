package mcpserver

import "github.com/Dela-Agent-Project/sjtu-mcp/internal/services/activity"

func addActivityTools(server *toolSet, client *activity.Client) {
	addReadTool(server, "list_sjtu_activity_types", "第二课堂 · 类型",
		"列出第二课堂活动类型，用返回的 id 查询 list_sjtu_activities。需在本机单独登录第二课堂，不要在对话中索取令牌。", client.ListActivityTypes)
	addReadTool(server, "list_sjtu_activities", "第二课堂 · 活动列表",
		"查第二课堂指定类型的活动、地点、报名时间与名额。默认类型 1，query 只筛选本页，sourceTotal 是筛选前总数。available 用平台筛选，不保证录取。hot 查热门。只读，报名请让用户在原页办理。", client.ListActivities)
	addReadTool(server, "get_sjtu_activity", "第二课堂 · 报名信息",
		"仅在用户希望查看活动详情及本人报名状态时，用 list_sjtu_activities 返回的 id 查询。已报名不等于已录取。未知报名方式和时间请核对原页，不提交表单。", client.GetActivity)
}
