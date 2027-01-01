package cli

import (
	"context"
	"io"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/curriculum"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

var curriculumCommand = serviceCommand{
	name:    "curriculum",
	summary: "按年级或专业查学校公开培养计划（无需登录）",
	help: `sjtu-mcp curriculum  公开培养计划（无需登录）
  curriculum list [--cohort 2026|all] [--query 专业名、学院或专业代码] [--page 页码]
    默认查目录中的所有年级和专业。筛选条件会发往校方公开目录，每页最多 24 项。
    这里显示专业要求。个人修读进度用已登录的 study_progress 工具核对。
  curriculum detail --id 主修计划编号
    查课程模块、最低学分、修读要求和可选课程组。上下级学分有包含关系。
  curriculum courses --id 主修计划编号 [--scope plan|group|all] [--query 关键词] [--page 页码]
    默认查计划直接列出的课程，可用 group 只看课程组候选。按课号、课名、学期或模块检索。
  curriculum minors [--cohort 2025] [--query 辅修专业名或代码]
    默认查学校已公布的最新辅修年级，同时列出可查年级。关键词留在本机。
  curriculum minor --cohort 2025 --code FX073
    用同一年级的辅修代码查课程、学分、课程性质与各组要求。报名条件请核对教务处通知。
  --json  输出结构化数据`,
	run: bindCommand((*services.Client).Public, runCurriculum),
}

func runCurriculum(ctx context.Context, public shared.Public, action string, rest []string, out io.Writer) error {
	client := &curriculum.Client{Public: public}
	switch action {
	case "minors", "minor":
		pf, err := parseStrictFlags(rest, map[string]bool{"cohort": true, "query": action == "minors", "code": action == "minor"}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		var data any
		var text string
		if action == "minors" {
			data, text, err = client.ListMinors(ctx, curriculum.MinorsQuery{Cohort: pf.values["cohort"], Query: pf.values["query"]})
		} else {
			data, text, err = client.GetMinorCurriculum(ctx, curriculum.MinorQuery{Cohort: pf.values["cohort"], Code: pf.values["code"]})
		}
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "list", "detail", "courses":
		pf, err := parseStrictFlags(rest, map[string]bool{"cohort": action == "list", "id": action != "list", "scope": action == "courses", "query": action != "detail", "page": action != "detail"}, map[string]bool{"json": true})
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
		plan := curriculum.CurriculumQuery{ID: pf.values["id"]}
		switch action {
		case "list":
			data, text, err = client.ListCurricula(ctx, curriculum.CurriculaQuery{Cohort: pf.values["cohort"], Query: pf.values["query"], Page: pageNum})
		case "detail":
			data, text, err = client.GetCurriculum(ctx, plan)
		case "courses":
			data, text, err = client.ListCurriculumCourses(ctx, curriculum.CurriculumCoursesQuery{CurriculumQuery: plan, Scope: pf.values["scope"], Query: pf.values["query"], Page: pageNum})
		}
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	default:
		return core.NewFailure(core.ErrUsage)
	}
}
