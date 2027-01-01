package lectures

import "github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"

type Client struct{ shared.Public }

// Meta lists the tools offered by this service.
func Meta() shared.ServiceMeta {
	return shared.ServiceMeta{
		ID:    "lectures",
		Group: "教学与资讯",
		Name:  "学术讲座",
		Tags:  "讲座日程 · 主讲人 · 地点与介绍",
		Tools: []shared.ToolMeta{
			{Name: "list_sjtu_lectures", Description: "按日期、主讲人、地点或主题筛选新闻学术网当页讲座。"},
			{Name: "read_sjtu_lecture", Description: "查看开讲时间、地点、主办单位和讲座介绍。"},
		},
	}
}
