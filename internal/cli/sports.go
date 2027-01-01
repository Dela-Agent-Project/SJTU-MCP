package cli

import (
	"context"
	"io"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/sports"
)

var sportsCommand = serviceCommand{
	name:    "sports",
	summary: "查运动项目、场馆和常规时段（无需登录）",
	help: `sjtu-mcp sports  体育场馆（无需登录）
  sports types [--campus 校区]
    查平台项目名，如羽毛球
  sports list [--campus 校区] [--sport 项目全名] [--query 场馆关键词] [--mode individual|event]
    查个人预约目录（默认）或专场活动目录。项目名会发给场馆平台，馆名在本机筛选
    显示常规时段，余场和临时闭馆需在平台核对。只读目录，不预约
  --json  输出结构化数据`,
	run: bindCommand((*services.Client).Public, runSports),
}

func runSports(ctx context.Context, public shared.Public, action string, rest []string, out io.Writer) error {
	client := &sports.Client{Public: public}
	switch action {
	case "types", "list":
		list := action == "list"
		pf, err := parseStrictFlags(rest, map[string]bool{"campus": true, "sport": list, "mode": list, "query": list}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		for _, value := range pf.values {
			if strings.TrimSpace(value) == "" {
				return core.NewFailure(core.ErrUsage)
			}
		}
		var data any
		var text string
		if list {
			data, text, err = client.SportsVenues(ctx, sports.SportsVenuesQuery{Campus: pf.values["campus"], Sport: pf.values["sport"], Query: pf.values["query"], Mode: pf.values["mode"]})
		} else {
			data, text, err = client.SportsTypes(ctx, sports.SportsTypesQuery{Campus: pf.values["campus"]})
		}
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	default:
		return core.NewFailure(core.ErrUsage)
	}
}
