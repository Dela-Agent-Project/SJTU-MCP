package cli

import (
	"context"
	"io"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	campusmap "github.com/Dela-Agent-Project/sjtu-mcp/internal/services/map"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

var mapCommand = serviceCommand{
	name:    "map",
	summary: "查校园地点、设施与开放时段（无需登录）",
	help: `sjtu-mcp map  交大电子地图（无需登录）
  map search --query 地点 [--campus 校区] [--category 类别] [--page 页码]
    校区可选闵行（默认）、徐汇、黄浦、长宁或张江。地点关键词会发给学校，请勿包含个人信息。
  map place --id 地点编号
    按编号查地址、常规时段或简介。字段因地点而异，临时调整请核对官方通知。
  --json  输出结构化数据`,
	run: bindCommand((*services.Client).Public, runMap),
}

func runMap(ctx context.Context, public shared.Public, action string, rest []string, out io.Writer) error {
	client := &campusmap.Client{Public: public}
	switch action {
	case "search":
		pf, page, err := parseListFlags(rest, "campus", "category")
		if err != nil {
			return err
		}
		data, text, err := client.SearchPlaces(ctx, campusmap.PlacesQuery{Query: pf.values["query"], Campus: pf.values["campus"], Category: pf.values["category"], Page: page})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "place":
		pf, err := parseQueryFlags(rest, "id")
		if err != nil {
			return err
		}
		id, err := parsePosInt(pf.values["id"])
		if err != nil {
			return err
		}
		data, text, err := client.GetPlace(ctx, campusmap.PlaceQuery{ID: id})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	default:
		return core.NewFailure(core.ErrUsage)
	}
}
