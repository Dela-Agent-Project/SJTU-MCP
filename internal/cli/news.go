package cli

import (
	"context"
	"io"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/news"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

var newsCommand = serviceCommand{
	name:    "news",
	summary: "查交大新闻、学校通告与后勤通知（无需登录）",
	help: `sjtu-mcp news  校园资讯（无需登录）
  news info --section overview|contacts
    查看学校简介或信息公开网列出的校区联系方式
  news recent [--days 天数] [--query 关键词]
    汇总学校、教务处、研究生院和后勤中心通知首页，默认近 7 天，在本机筛选标题。
  news list [--category general|headlines|research|notices] [--query 关键词] [--page 页码]
    综合新闻（默认）、交大要闻、探索发现或学校通告。关键词仅筛选当前页标题。
  news read --id <列表中的完整编号>
    读取一篇新闻或通告的正文与原文链接
  news logistics [--query 标题关键词] [--since today|YYYY-MM-DD] [--before YYYY-MM-DD] [--page 页码]
    标题关键词发送至后勤中心。日期只筛当前页的发布日期，含起始日，不含结束日。
    本栏目只返回标题、日期和原文入口，执行时间请看原文。news read 仅适用于 news list。
  --json  输出结构化数据`,
	run: bindCommand((*services.Client).Public, runNews),
}

func runNews(ctx context.Context, public shared.Public, action string, rest []string, out io.Writer) error {
	client := &news.Client{Public: public}
	switch action {
	case "info":
		pf, err := parseQueryFlags(rest, "section")
		if err != nil {
			return err
		}
		data, text, err := client.UniversityInfo(ctx, news.UniversityQuery{Section: pf.values["section"]})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "recent":
		return runRecentNotices(ctx, public, rest, out)
	case "logistics":
		return runLogisticsNotices(ctx, public, rest, out)
	case "list":
		pf, page, err := parseListFlags(rest, "category")
		if err != nil {
			return err
		}
		data, text, err := client.ListNews(ctx, news.NewsQuery{Category: pf.values["category"], Query: pf.values["query"], Page: page})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "read":
		pf, err := parseQueryFlags(rest, "id")
		if err != nil {
			return err
		}
		data, text, err := client.ReadNews(ctx, news.NewsReadQuery{ID: pf.values["id"]})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	default:
		return core.NewFailure(core.ErrUsage)
	}
}
