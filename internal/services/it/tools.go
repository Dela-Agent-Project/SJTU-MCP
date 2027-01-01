package it

import "github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"

type Client struct{ shared.Public }

// Meta lists the tools offered by this service.
func Meta() shared.ServiceMeta {
	return shared.ServiceMeta{
		ID:    "it",
		Group: "软件与网络",
		Name:  "网络信息中心",
		Tags:  "账号与邮箱 · 校园网 · 信息服务指南",
		Tools: []shared.ToolMeta{
			{Name: "list_sjtu_it_guides", Description: "查校园网、eduroam、VPN、校园卡、邮箱等服务的使用说明和常见问题。"},
			{Name: "read_sjtu_it_guide", Description: "阅读站内指南、更新时间和原文链接。图片和附件请看原页。"},
		},
	}
}
