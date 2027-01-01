package cli

import (
	"context"
	"io"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/gates"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

var gatesCommand = serviceCommand{
	name:    "gates",
	summary: "查校门时段、临时关闭与通行限制（无需登录）",
	help: `sjtu-mcp gates  校门通行（无需登录）
  gates list [--campus 校区] [--query 门名或地址]
    查看交大生活公布的关闭标记、分时段安排、车辆限制和进出方向
    例如 gates list --campus 闵行 --query 校医院
  --json  输出结构化数据`,
	run: bindCommand((*services.Client).Public, runGates),
}

func runGates(ctx context.Context, public shared.Public, action string, rest []string, out io.Writer) error {
	client := &gates.Client{Public: public}
	switch action {
	case "list":
		pf, err := parseQueryFlags(rest, "campus", "query")
		if err != nil {
			return err
		}
		data, text, err := client.ListGates(ctx, gates.GatesQuery{Campus: pf.values["campus"], Query: pf.values["query"]})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	default:
		return core.NewFailure(core.ErrUsage)
	}
}
