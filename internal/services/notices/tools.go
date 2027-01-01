package notices

import "github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"

type Client struct{ shared.Public }

// Meta lists the tools offered by this service.
func Meta() shared.ServiceMeta {
	return shared.ServiceMeta{
		ID:    "notices",
		Group: "教学与资讯",
		Name:  "近期通知汇总",
		Tags:  "学校通告 · 教务处 · 研究生院 · 后勤中心",
		Tools: []shared.ToolMeta{
			{Name: "list_sjtu_recent_notices", Description: "按发布日期合并四个栏目首页的公开通知，关键词仅用于本机筛选标题。"},
		},
	}
}
