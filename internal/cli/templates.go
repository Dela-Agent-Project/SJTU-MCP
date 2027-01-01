package cli

import (
	"context"
	"io"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/templates"
)

var templatesCommand = serviceCommand{
	name:    "templates",
	summary: "找交大 PPT、Word 和毕业论文模板（无需登录）",
	help: `sjtu-mcp templates  交大模板与写作资料（无需登录）
  templates search [--category all|campus|undergraduate|graduate|community] [--query 关键词] [--page 页码]
    依次为全部、校园通用、本科毕设、研究生论文、SJTUG 社区示例。只提供链接
  --json  输出结构化数据`,
	run: bindCommand((*services.Client).Public, runTemplates),
}

func runTemplates(ctx context.Context, public shared.Public, action string, rest []string, out io.Writer) error {
	client := &templates.Client{Public: public}
	switch action {
	case "search":
		pf, page, err := parseListFlags(rest, "category")
		if err != nil {
			return err
		}
		data, text, err := client.SearchTemplates(ctx, templates.TemplatesQuery{Category: pf.values["category"], Query: pf.values["query"], Page: optionalPage(page)})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	default:
		return core.NewFailure(core.ErrUsage)
	}
}
