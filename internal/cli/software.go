package cli

import (
	"context"
	"io"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/software"
)

var softwareCommand = serviceCommand{
	name:    "software",
	summary: "查校园正版软件、系统支持和授权说明（无需登录）",
	help: `sjtu-mcp software  正版软件（无需登录）
  software list [--query 名称或类别]
    例如 software list --query 科学计算
  software detail --id 目录返回的编号
    查校方标注的版本、支持系统、授权关键词和帮助栏目
  --json  输出结构化数据`,
	run: bindCommand((*services.Client).Public, runSoftware),
}

func runSoftware(ctx context.Context, public shared.Public, action string, rest []string, out io.Writer) error {
	client := &software.Client{Public: public}
	switch action {
	case "list", "detail":
		pf, err := parseStrictFlags(rest, map[string]bool{"query": action == "list", "id": action == "detail"}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		var data any
		var text string
		if action == "list" {
			data, text, err = client.ListSoftware(ctx, software.SoftwareQuery{Query: pf.values["query"]})
		} else {
			data, text, err = client.SoftwareDetail(ctx, software.SoftwareDetailQuery{ID: pf.values["id"]})
		}
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	default:
		return core.NewFailure(core.ErrUsage)
	}
}
