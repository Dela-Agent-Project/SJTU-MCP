package cli

import (
	"context"
	"io"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/bus"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

var busCommand = serviceCommand{
	name:    "bus",
	summary: "查校园巴士站点、通勤时刻和校区班车指南（无需登录）",
	help: `sjtu-mcp bus  校园交通（无需登录）
  bus stops [--direction 顺时针|逆时针] [--query 站名]
    查闵行校园巴士沿线站点和对应编号，起点与终点可能同名
  bus route --from 上车站 --to 下车站
    按校内站序查方向和途经站，可用包图、四餐等简称。不跨菁菁堂终点，不含地铁站短驳
  bus timetable --direction 顺时针|逆时针 --id 编号
    查指定方向和站点的计划时刻。请核对执行日期，非实时到站
  bus commute --from 徐汇|闵行
    查校区间通勤计划，核对交大生活当天参考表和后勤特殊安排
  bus guide
    阅读后勤班车指南，查看校区间乘车要求和时刻表原图链接
  --json  输出结构化数据`,
	run: bindCommand((*services.Client).Public, runBus),
}

func runBus(ctx context.Context, public shared.Public, action string, rest []string, out io.Writer) error {
	client := &bus.Client{Public: public}
	switch action {
	case "stops":
		pf, err := parseQueryFlags(rest, "direction", "query")
		if err != nil {
			return err
		}
		data, text, err := client.BusStops(ctx, bus.BusStopsQuery{Direction: pf.values["direction"], Query: pf.values["query"]})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "route":
		pf, err := parseQueryFlags(rest, "from", "to")
		if err != nil {
			return err
		}
		data, text, err := client.BusRoutes(ctx, bus.BusRouteQuery{From: pf.values["from"], To: pf.values["to"]})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "timetable":
		pf, err := parseQueryFlags(rest, "direction", "id")
		if err != nil {
			return err
		}
		id, err := parsePosInt(pf.values["id"])
		if err != nil {
			return err
		}
		data, text, err := client.BusTimetable(ctx, bus.BusTimetableQuery{Direction: pf.values["direction"], ID: id})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "commute":
		pf, err := parseQueryFlags(rest, "from")
		if err != nil {
			return err
		}
		data, text, err := client.CommuteTimetable(ctx, bus.CommuteQuery{From: pf.values["from"]})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "guide":
		pf, err := parseQueryFlags(rest)
		if err != nil {
			return err
		}
		data, text, err := client.ShuttleGuide(ctx, struct{}{})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	default:
		return core.NewFailure(core.ErrUsage)
	}
}
