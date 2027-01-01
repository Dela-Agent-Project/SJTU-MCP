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
		Tags:    "分类 · 主题 · 搜索 · 读帖",
		Summary: "仅申请只读访问权限，供 AI 助手检索与阅读公开主题；非官方客户端须先取得社区许可。",
		Tools: []shared.ToolMeta{
			{Name: "list_shuiyuan_categories", Description: "列出当前账号可以访问的水源社区分类。"},
			{Name: "list_shuiyuan_topics", Description: "查看最新主题，也可以按分类筛选。"},
			{Name: "search_shuiyuan_topics", Description: "按关键词搜索社区主题，查看相关内容摘要。"},
			{Name: "read_shuiyuan_topic", Description: "阅读指定主题的正文和回复，支持分页查看。"},
		},
	}
}
