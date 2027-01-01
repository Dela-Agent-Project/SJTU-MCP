package cli

import (
	"context"
	"io"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/career"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

var careerCommand = serviceCommand{
	name:    "career",
	summary: "查就业网招聘、实习、宣讲会与双选会（无需登录）",
	help: `sjtu-mcp career  就业网（无需登录）
  career jobs [--kind jobs|internship] [--query 单位或主题] [--role 岗位名] [--major 专业名] [--page 页码]
    搜索条件会发往就业网，默认查招聘信息，实习信息用 internship。结果含往期公告。
  career job --id 公告编号 [--page 页码]
    每页最多 10 个岗位，工作地点、学历和专业要求以原文为准。
  career events [--kind talk|online|fair] [--when upcoming|all|today|tomorrow|YYYY-MM-DD] [--query 关键词] [--page 页码]
    默认查即将举办的专场宣讲会。关键词会发往就业网。空中宣讲会用 online，双选会用 fair。
    双选会只支持 upcoming 或 all。按日期查询宣讲会时包含当天已结束和已取消的场次。
  --json  输出结构化数据`,
	run: bindCommand((*services.Client).Public, runCareer),
}

func runCareer(ctx context.Context, public shared.Public, action string, rest []string, out io.Writer) error {
	client := &career.Client{Public: public}
	switch action {
	case "jobs", "job", "events":
		pf, err := parseStrictFlags(rest, map[string]bool{"id": action == "job", "role": action == "jobs", "major": action == "jobs", "kind": action != "job", "when": action == "events", "query": action != "job", "page": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		page, err := intFlag(pf.values, "page")
		if err != nil {
			return err
		}
		pageNum := optionalPage(page)
		var data any
		var text string
		switch action {
		case "jobs":
			data, text, err = client.SearchJobPostings(ctx, career.JobPostingsQuery{Kind: pf.values["kind"], Query: pf.values["query"], Role: pf.values["role"], Major: pf.values["major"], Page: pageNum})
		case "job":
			data, text, err = client.GetJobPosting(ctx, career.JobPostingQuery{ID: pf.values["id"], Page: pageNum})
		case "events":
			data, text, err = client.ListCareerEvents(ctx, career.CareerEventsQuery{Kind: pf.values["kind"], When: pf.values["when"], Query: pf.values["query"], Page: pageNum})
		}
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	default:
		return core.NewFailure(core.ErrUsage)
	}
}
