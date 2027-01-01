package graduate

import "github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"

type Client struct{ shared.Public }

// Meta lists the tools offered by this service.
func Meta() shared.ServiceMeta {
	return shared.ServiceMeta{
		ID:    "graduate",
		Group: "教学与资讯",
		Name:  "研究生院",
		Tags:  "培养通知 · 学位学科 · 办事表格",
		Tools: []shared.ToolMeta{
			{Name: "list_sjtu_graduate_notices", Description: "从研究生院六个栏目查询站内公告。"},
			{Name: "read_sjtu_graduate_notice", Description: "查公告正文、原文和附件链接。个人考试另查。"},
			{Name: "search_sjtu_graduate_forms", Description: "查缓考、培养计划、答辩等表格，返回研究生院下载中心的文件链接。"},
		},
	}
}
