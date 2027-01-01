package logistics

import "github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"

type Client struct{ shared.Public }

// Meta lists the tools offered by this service.
func Meta() shared.ServiceMeta {
	return shared.ServiceMeta{
		ID:    "logistics",
		Group: "餐饮、运动与出行",
		Name:  "后勤通知",
		Tags:  "巴士调整 · 通勤班车 · 假期服务",
		Tools: []shared.ToolMeta{
			{Name: "search_sjtu_logistics_notices", Description: "按标题搜索巴士、班车等后勤通知，按当页发布日期筛选，返回原文链接。"},
		},
	}
}
