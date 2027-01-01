package cli

import (
	"context"
	"io"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/mirrors"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

var mirrorsCommand = serviceCommand{
	name:    "mirrors",
	summary: "查交大开源镜像同步状态和使用帮助（无需登录）",
	help: `sjtu-mcp mirrors  交大开源镜像（无需登录）
  mirrors list [--query 项目名] [--page 页码]
    例如 mirrors list --query pip
    列出同步状态、上次成功时间和配置帮助链接，不修改软件源
  --json  输出结构化数据`,
	run: bindCommand((*services.Client).Public, runMirrors),
}

func runMirrors(ctx context.Context, public shared.Public, action string, rest []string, out io.Writer) error {
	client := &mirrors.Client{Public: public}
	switch action {
	case "list":
		pf, page, err := parseListFlags(rest)
		if err != nil {
			return err
		}
		data, text, err := client.SearchMirrors(ctx, mirrors.MirrorsQuery{Query: pf.values["query"], Page: page})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	default:
		return core.NewFailure(core.ErrUsage)
	}
}
