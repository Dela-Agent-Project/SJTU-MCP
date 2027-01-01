package cli

import (
	"context"
	"io"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/study"
)

var studyCommand = serviceCommand{
	name:    "study",
	summary: "按教学楼和教室号查自习教室（无需登录）",
	help: `sjtu-mcp study  自习教室（无需登录）
  study rooms [--building 教学楼全名] [--query 教室名或编号] [--page 页码]
    例如 --building 上院 只查上院，不含东上院。每页 20 间
    数据源未注明统计时间，上报人数不能用来推算空座或开门状态
  --json  输出结构化数据`,
	run: bindCommand((*services.Client).Public, runStudy),
}

func runStudy(ctx context.Context, public shared.Public, action string, rest []string, out io.Writer) error {
	client := &study.Client{Public: public}
	switch action {
	case "rooms":
		pf, page, err := parseListFlags(rest, "building")
		if err != nil {
			return err
		}
		data, text, err := client.StudyRooms(ctx, study.StudyRoomsQuery{Building: pf.values["building"], Query: pf.values["query"], Page: page})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	default:
		return core.NewFailure(core.ErrUsage)
	}
}
