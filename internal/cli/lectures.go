package cli

import (
	"context"
	"io"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/lectures"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

var lecturesCommand = serviceCommand{
	name:    "lectures",
	summary: "查学术讲座时间、地点与主讲人（无需登录）",
	help: `sjtu-mcp lectures  学术讲座（无需登录）
  lectures list [--query 关键词] [--since today|YYYY-MM-DD] [--before YYYY-MM-DD] [--page 页码]
    筛选当前页的标题、系列、主讲人、地点和开讲日期（含起日，不含止日）。省略日期包括往期讲座。
  lectures read --id <列表中的完整编号>
    查看讲座介绍、主办单位和原文链接
  --json  输出结构化数据`,
	run: bindCommand((*services.Client).Public, runLectures),
}

func runLectures(ctx context.Context, public shared.Public, action string, rest []string, out io.Writer) error {
	client := &lectures.Client{Public: public}
	switch action {
	case "list":
		pf, page, err := parseListFlags(rest, "since", "before")
		if err != nil {
			return err
		}
		data, text, err := client.ListLectures(ctx, lectures.LecturesQuery{Query: pf.values["query"], Since: pf.values["since"], Before: pf.values["before"], Page: page})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "read":
		pf, err := parseQueryFlags(rest, "id")
		if err != nil {
			return err
		}
		data, text, err := client.ReadLecture(ctx, lectures.LectureReadQuery{ID: pf.values["id"]})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	default:
		return core.NewFailure(core.ErrUsage)
	}
}
