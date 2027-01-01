package shuiyuan

import (
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

type Client struct{ account.Session }

// Meta lists the tools offered by this service.
func Meta() shared.ServiceMeta {
	return shared.ServiceMeta{
		ID:      core.ServiceShuiyuan,
		Group:   "账号服务",
		Name:    core.ServiceNames[core.ServiceShuiyuan],
		Tags:    "分类与标签 · 主题 · 书签与通知",
		Summary: "只读检索主题、本人书签和近期通知。使用前须取得社区许可。",
		Tools: []shared.ToolMeta{
			{Name: "list_shuiyuan_categories", Description: "列出当前账号可以访问的水源社区分类。"},
			{Name: "list_shuiyuan_tags", Description: "按名称查社区标签及话题数。"},
			{Name: "list_shuiyuan_topics", Description: "查看最新主题，可按分类编号或标签名筛选。"},
			{Name: "list_shuiyuan_bookmarks", Description: "分页查本人收藏的主题、备注与提醒时间。"},
			{Name: "list_shuiyuan_notifications", Description: "查近期通知及未读状态，不标记已读。"},
			{Name: "search_shuiyuan_topics", Description: "按关键词搜索社区主题，查看相关内容摘要。"},
			{Name: "read_shuiyuan_topic", Description: "阅读指定主题的正文和回复，支持分页查看。"},
		},
	}
}
