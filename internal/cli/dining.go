package cli

import (
	"context"
	"io"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/dining"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

var diningCommand = serviceCommand{
	name:    "dining",
	summary: "查餐厅、档口、供餐餐次和就餐指数（无需登录）",
	help: `sjtu-mcp dining  校园餐饮（无需登录）
  dining list [--campus 校区] [--query 餐厅名]
    交大生活就餐指数覆盖的餐厅，如 --campus 闵行 --query 二餐
  dining index --id 餐厅编号
    查看分区、供餐餐次和校方指数。非供餐时段、缺失或过期时不推算
  dining compare --ids 200,700
    比较 2 至 4 家餐厅的分区指数和统计时间。编号用英文逗号分隔
  dining guide [--campus 闵行|徐汇] [--query 关键词]
    读后勤就餐指南。按餐厅查档口与常规时段，楼层词用空格隔开，如 --query "二餐 二楼 陈香贵"
  --json  输出结构化数据`,
	run: bindCommand((*services.Client).Public, runDining),
}

func runDining(ctx context.Context, public shared.Public, action string, rest []string, out io.Writer) error {
	client := &dining.Client{Public: public}
	switch action {
	case "list", "guide":
		pf, err := parseQueryFlags(rest, "campus", "query")
		if err != nil {
			return err
		}
		var data any
		var text string
		if action == "guide" {
			data, text, err = client.SearchDiningGuide(ctx, dining.DiningGuideQuery{Campus: pf.values["campus"], Query: pf.values["query"]})
		} else {
			data, text, err = client.ListCanteens(ctx, dining.CanteensQuery{Campus: pf.values["campus"], Query: pf.values["query"]})
		}
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "compare":
		pf, err := parseQueryFlags(rest, "ids")
		if err != nil {
			return err
		}
		var ids []int
		for part := range strings.SplitSeq(pf.values["ids"], ",") {
			id, err := parsePosInt(strings.TrimSpace(part))
			if err != nil || len(ids) >= 4 {
				return core.NewFailure(core.ErrUsage)
			}
			ids = append(ids, id)
		}
		data, text, err := client.CompareDiningIndices(ctx, dining.DiningCompareQuery{IDs: ids})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "index":
		pf, err := parseQueryFlags(rest, "id")
		if err != nil {
			return err
		}
		id, err := parsePosInt(pf.values["id"])
		if err != nil {
			return err
		}
		data, text, err := client.DiningIndex(ctx, dining.CanteenQuery{ID: id})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	default:
		return core.NewFailure(core.ErrUsage)
	}
}
