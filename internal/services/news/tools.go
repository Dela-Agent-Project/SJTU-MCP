package news

import "github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"

type Client struct{ shared.Public }

// Meta lists the tools offered by this service.
func Meta() shared.ServiceMeta {
	return shared.ServiceMeta{
		ID:    "news",
		Group: "教学与资讯",
		Name:  "新闻与通告",
		Tags:  "综合新闻 · 交大要闻 · 探索发现 · 学校通告",
		Tools: []shared.ToolMeta{
			{Name: "get_sjtu_university_info", Description: "查学校简介或办学地点、校区地址、邮编及总机。"},
			{Name: "list_sjtu_news", Description: "按栏目浏览新闻与学校通告，可筛选当页标题。"},
			{Name: "read_sjtu_news", Description: "根据列表编号阅读纯文本正文，保留原文链接。"},
		},
	}
}
