package cli

import (
	"context"
	"io"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shuiyuan"
)

var shuiyuanCommand = serviceCommand{
	name:    "shuiyuan",
	summary: "查分类、标签、主题、书签和通知",
	help: `sjtu-mcp login shuiyuan  连接服务
  shuiyuan categories
    列出水源社区分类
  shuiyuan tags [--query 关键词] [--page 页码] [--limit 条数]
    按名称在本机筛选标签，默认每页 30 条，最多 50 条
  shuiyuan topics [--category 编号 | --tag 标签名] [--page 页码]
    查看最新主题，分类与标签不能同时指定
  shuiyuan bookmarks [--page 页码]
    查看本人的主题书签、备注和提醒时间
  shuiyuan notifications [--unread] [--limit 条数]
    查看最近一页通知，默认 15 条，最多 30 条。不会标记已读
  shuiyuan search --query <值> [--page <值>]
    搜索水源社区主题
  shuiyuan topic --topic <值> [--page <值>] [--limit <值>]
    分页读取主题楼层
  --json  输出结构化数据`,
	run: bindCommand((*services.Client).Shuiyuan, runShuiyuan),
}

func runShuiyuan(ctx context.Context, client *shuiyuan.Client, action string, rest []string, out io.Writer) error {
	switch action {
	case "categories":
		pf, err := parseQueryFlags(rest)
		if err != nil {
			return err
		}
		data, text, err := client.ListShuiyuanCategories(ctx)
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "tags":
		pf, page, err := parseListFlags(rest, "limit")
		if err != nil {
			return err
		}
		limit, err := intFlag(pf.values, "limit")
		if err != nil {
			return err
		}
		data, text, err := client.ListTags(ctx, shuiyuan.TagsQuery{Query: pf.values["query"], Page: page, Limit: limit})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "bookmarks":
		pf, err := parseQueryFlags(rest, "page")
		if err != nil {
			return err
		}
		page, err := intFlag(pf.values, "page")
		if err != nil {
			return err
		}
		data, text, err := client.ListBookmarks(ctx, shuiyuan.BookmarksQuery{Page: page})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "notifications":
		pf, err := parseStrictFlags(rest, map[string]bool{"limit": true}, map[string]bool{"json": true, "unread": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		limit, err := intFlag(pf.values, "limit")
		if err != nil {
			return err
		}
		data, text, err := client.ListNotifications(ctx, shuiyuan.NotificationsQuery{UnreadOnly: pf.bools["unread"], Limit: limit})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "topics":
		pf, err := parseQueryFlags(rest, "category", "tag", "page")
		if err != nil {
			return err
		}
		cat, err := intFlag(pf.values, "category")
		if err != nil {
			return err
		}
		page, err := intFlag(pf.values, "page")
		if err != nil {
			return err
		}
		data, text, err := client.ListShuiyuanTopics(ctx, shuiyuan.TopicsQuery{Category: cat, Tag: pf.values["tag"], Page: page})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "search":
		pf, page, err := parseListFlags(rest)
		if err != nil {
			return err
		}
		data, text, err := client.SearchShuiyuanTopics(ctx, pf.values["query"], page)
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "topic":
		pf, err := parseQueryFlags(rest, "topic", "page", "limit")
		if err != nil {
			return err
		}
		topic, err := parsePosInt(pf.values["topic"])
		if err != nil {
			return err
		}
		page, err := intFlag(pf.values, "page")
		if err != nil {
			return err
		}
		limit, err := intFlag(pf.values, "limit")
		if err != nil {
			return err
		}
		data, text, err := client.ReadShuiyuanTopic(ctx, topic, page, limit)
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	default:
		return core.NewFailure(core.ErrUsage)
	}
}
