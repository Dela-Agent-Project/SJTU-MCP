package library

import "github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"

type Client struct{ shared.Public }

// Meta lists the tools offered by this service.
func Meta() shared.ServiceMeta {
	return shared.ServiceMeta{
		ID:    "library",
		Group: "学习空间",
		Name:  "图书馆",
		Tags:  "开放时段 · 人数与通知 · 数据库",
		Tools: []shared.ToolMeta{
			{Name: "search_sjtu_library_databases", Description: "按学科与文献类型找电子数据库和馆方详情页。"},
			{Name: "get_sjtu_library_hours", Description: "查看图书馆常规开放时间和考试季说明。"},
			{Name: "search_sjtu_library_notices", Description: "按关键词查节假日安排、临时调整与图书馆新闻。"},
			{Name: "get_sjtu_library_borrowing_rules", Description: "按关键词查看馆方公布的借阅资格、期限、续借与预约规则。"},
			{Name: "get_sjtu_library_counts", Description: "查看馆方发布的人数快照及统计时间，过期时提示。"},
		},
	}
}
