package cli

import (
	"context"
	"io"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/graduate"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

var graduateCommand = serviceCommand{
	name:    "graduate",
	summary: "查研究生院公告、附件与办事表格（无需登录）",
	help: `sjtu-mcp graduate  研究生院（无需登录）
  graduate list [--category all|training|degree|exchange|career|work] [--query 关键词] [--page 页码]
    通知公告、培养信息、学位学科、国际交流、学术就业、工作信息。只在当前页筛选站内文章标题
  graduate read --id <列表中的完整编号>
    读取公告正文及附件链接。复杂表格和图片需核对原文，个人考试另查
  graduate forms [--category all|training|degree|exchange|other] [--query 关键词] [--page 页码]
    搜索研究生院下载中心的培养管理、学位学科、国际交流和其他表格。只返回链接
  --json  输出结构化数据`,
	run: bindCommand((*services.Client).Public, runGraduate),
}

func runGraduate(ctx context.Context, public shared.Public, action string, rest []string, out io.Writer) error {
	client := &graduate.Client{Public: public}
	switch action {
	case "forms":
		pf, page, err := parseListFlags(rest, "category")
		if err != nil {
			return err
		}
		data, text, err := client.SearchGraduateForms(ctx, graduate.GraduateFormsQuery{Category: pf.values["category"], Query: pf.values["query"], Page: optionalPage(page)})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "list":
		pf, page, err := parseListFlags(rest, "category")
		if err != nil {
			return err
		}
		data, text, err := client.GraduateNotices(ctx, graduate.GraduateQuery{Category: pf.values["category"], Query: pf.values["query"], Page: page})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "read":
		pf, err := parseQueryFlags(rest, "id")
		if err != nil {
			return err
		}
		data, text, err := client.ReadGraduateNotice(ctx, graduate.GraduateReadQuery{ID: pf.values["id"]})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	default:
		return core.NewFailure(core.ErrUsage)
	}
}
