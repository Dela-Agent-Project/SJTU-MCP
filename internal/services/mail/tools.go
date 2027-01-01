package mail

import (
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

type Client struct {
	account.Session
	MailDialer MailDialer
}

// Meta lists the tools offered by this service.
func Meta() shared.ServiceMeta {
	return shared.ServiceMeta{
		ID:      core.ServiceMail,
		Group:   "账号服务",
		Name:    core.ServiceNames[core.ServiceMail],
		Tags:    "计数 · 查信 · 读正文 · 下载附件",
		Summary: "通过加密只读 IMAP 在线查信、读信与下载附件，不改变已读状态，不建本地邮件库。",
		Tools: []shared.ToolMeta{
			{Name: "list_sjtu_mail_folders", Description: "查看邮箱文件夹及各文件夹的邮件数量。"},
			{Name: "count_sjtu_mail", Description: "按未读、星标、发件人或收件日期等条件统计，只返回邮件数量。"},
			{Name: "search_sjtu_mail", Description: "搜索指定文件夹的邮件，支持未读与星标筛选，查看主题、发件人、日期和附件清单。"},
			{Name: "read_sjtu_mail", Description: "阅读邮件正文和附件信息，保留邮件原有的已读状态。"},
			{Name: "download_sjtu_mail_attachment", Description: "将指定附件下载到本机，单个文件最大为 50 MiB，不覆盖已有文件。"},
		},
	}
}
