package cli

import (
	"context"
	"io"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/activity"
)

var activityCommand = serviceCommand{
	name:    "activity",
	summary: "按类型、名额查活动和本人报名状态，仅在原页报名。",
	help: `sjtu-mcp login activity  在独立窗口使用 jAccount 登录第二课堂
  activity types
  activity list [--type 类型编号] [--page 页码] [--available] [--query 关键词]
  activity list --hot [--type 类型编号] [--query 关键词]
    默认类型 1。只在返回页中筛选名称、地点、主办方或主讲人。
  activity detail --id 活动编号
    查看本人报名状态。报名、取消和录取情况请在活动平台核对。
  --json  输出结构化数据`,
	run: bindCommand((*services.Client).Activity, runActivity),
}

func runActivity(ctx context.Context, client *activity.Client, action string, rest []string, out io.Writer) error {
	switch action {
	case "types", "list", "detail":
		list := action == "list"
		pf, err := parseStrictFlags(rest, map[string]bool{"type": list, "page": list, "query": list, "id": action == "detail"}, map[string]bool{"json": true, "available": list, "hot": list})
		if err != nil || len(pf.positionals) != 0 {
			return core.NewFailure(core.ErrUsage)
		}
		var data any
		var text string
		switch action {
		case "types":
			data, text, err = client.ListActivityTypes(ctx, struct{}{})
		case "list":
			q := activity.ActivityListQuery{Query: pf.values["query"], Available: pf.bools["available"], Hot: pf.bools["hot"]}
			for k, p := range map[string]**int{"page": &q.Page, "type": &q.Type} {
				if v, ok := pf.values[k]; ok {
					id, e := parsePosInt(v)
					if e != nil {
						return e
					}
					*p = &id
				}
			}
			data, text, err = client.ListActivities(ctx, q)
		case "detail":
			id, e := parsePosInt(pf.values["id"])
			if e != nil {
				return e
			}
			data, text, err = client.GetActivity(ctx, activity.ActivityQuery{ID: id})
		}
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	default:
		return core.NewFailure(core.ErrUsage)
	}
}
