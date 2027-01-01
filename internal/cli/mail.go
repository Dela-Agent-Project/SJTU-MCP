package cli

import (
	"context"
	"io"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/mail"
)

var mailCommand = serviceCommand{
	name:    "mail",
	summary: "在线查询邮件、阅读和下载附件",
	help: `sjtu-mcp login mail  连接服务
  mail folders
    列出邮箱文件夹
  mail count [--folder <值>] [--query <值>] [--subject <值>] [--from <值>] [--unread] [--flagged] [--since <值>] [--before <值>]
    只返回符合所有条件的邮件数量。收件日期包含 since 当天，不含 before 当天。
  mail search [--folder <值>] [--query <值>] [--subject <值>] [--from <值>] [--unread] [--flagged] [--since <值>] [--before <值>] [--page <值>] [--limit <值>]
    在线搜索邮件摘要与附件清单
  mail read --id <值> [--folder <值>]
    阅读纯文本正文（不改变已读状态）
  mail download --id <值> --part <值> [--folder <值>]
    下载指定附件到 ~/.sjtu-mcp/downloads/
  --json  输出结构化数据`,
	run: bindCommand((*services.Client).Mail, runMail),
}

func runMail(ctx context.Context, client *mail.Client, action string, rest []string, out io.Writer) error {
	switch action {
	case "folders":
		pf, err := parseQueryFlags(rest)
		if err != nil {
			return err
		}
		data, text, err := client.ListMailFolders(ctx)
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "count", "search":
		pf, err := parseStrictFlags(
			rest,
			map[string]bool{"folder": true, "query": true, "subject": true, "from": true, "since": true, "before": true, "page": action == "search", "limit": action == "search"},
			map[string]bool{"json": true, "unread": true, "flagged": true},
		)
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		filters := mail.MailCountQuery{
			Folder: pf.values["folder"], Query: pf.values["query"], Subject: pf.values["subject"],
			From: pf.values["from"], Unread: pf.bools["unread"], Flagged: pf.bools["flagged"],
			Since: pf.values["since"], Before: pf.values["before"],
		}
		if action == "count" {
			data, text, err := client.CountMail(ctx, filters)
			if err != nil {
				return err
			}
			return writeOut(out, pf.bools["json"], data, text)
		}
		page, err := intFlag(pf.values, "page")
		if err != nil {
			return err
		}
		limit, err := intFlag(pf.values, "limit")
		if err != nil {
			return err
		}
		data, text, err := client.SearchMail(ctx, mail.MailSearchQuery{
			MailCountQuery: filters, Page: page, Limit: limit,
		})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "read":
		pf, err := parseQueryFlags(rest, "id", "folder")
		if err != nil {
			return err
		}
		data, text, err := client.ReadMail(ctx, pf.values["id"], pf.values["folder"])
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "download":
		pf, err := parseQueryFlags(rest, "id", "part", "folder")
		if err != nil {
			return err
		}
		data, text, err := client.DownloadMailAttachment(ctx, pf.values["id"], pf.values["folder"], pf.values["part"])
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	default:
		return core.NewFailure(core.ErrUsage)
	}
}
