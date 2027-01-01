package cli

import (
	"context"
	"io"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/it"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

var itCommand = serviceCommand{
	name:    "it",
	summary: "查交大信息服务指南和常见问题（无需登录）",
	help: `sjtu-mcp it  网络信息中心（无需登录）
  it list [--service 服务标识] [--query 关键词]
    不指定服务时列出服务目录。指定后在该项使用说明和常见问题中按标题筛选
    例如 it list --service wifi --query eduroam
  it read --id 文章编号
    阅读站内指南正文与更新时间，图片、附件和操作步骤请核对原页
  --json  输出结构化数据`,
	run: bindCommand((*services.Client).Public, runIT),
}

func runIT(ctx context.Context, public shared.Public, action string, rest []string, out io.Writer) error {
	client := &it.Client{Public: public}
	switch action {
	case "list", "read":
		pf, err := parseStrictFlags(rest, map[string]bool{"service": action == "list", "query": action == "list", "id": action == "read"}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		var data any
		var text string
		if action == "list" {
			data, text, err = client.ListITGuides(ctx, it.ITGuidesQuery{Service: pf.values["service"], Query: pf.values["query"]})
		} else {
			data, text, err = client.ReadITGuide(ctx, it.ITGuideReadQuery{ID: pf.values["id"]})
		}
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	default:
		return core.NewFailure(core.ErrUsage)
	}
}
