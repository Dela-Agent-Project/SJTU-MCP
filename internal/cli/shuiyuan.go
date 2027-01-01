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
	summary: "查看分类、主题、楼层和搜索",
	help: `sjtu-mcp login shuiyuan  连接服务
  shuiyuan categories
    列出水源社区分类
  shuiyuan topics [--category <值>] [--page <值>]
    查看最新主题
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
	case "topics":
		pf, err := parseQueryFlags(rest, "category", "page")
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
		data, text, err := client.ListShuiyuanTopics(ctx, cat, page)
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
