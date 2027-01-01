package career

import "github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"

type Client struct{ shared.Public }

// Meta lists the tools offered by this service.
func Meta() shared.ServiceMeta {
	return shared.ServiceMeta{
		ID:    "career",
		Group: "就业与实习",
		Name:  "交大就业网",
		Tags:  "招聘与实习 · 岗位要求 · 宣讲会与双选会",
		Tools: []shared.ToolMeta{
			{Name: "search_sjtu_job_postings", Description: "在交大就业网搜索招聘、实习公告，核对发布日期和截止日。"},
			{Name: "get_sjtu_job_posting", Description: "按公告编号查岗位地点、工作类型、学历和专业要求。"},
			{Name: "list_sjtu_career_events", Description: "查看宣讲会、双选会的时间、地点与原文，支持按举办日期查宣讲会。"},
		},
	}
}
