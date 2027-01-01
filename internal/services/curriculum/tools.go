package curriculum

import "github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"

type Client struct{ shared.Public }

// Meta lists the tools offered by this service.
func Meta() shared.ServiceMeta {
	return shared.ServiceMeta{
		ID:    "curriculum",
		Group: "教学与资讯",
		Name:  "公开培养计划",
		Tags:  "主修与辅修 · 模块与学分 · 课程与候选项",
		Tools: []shared.ToolMeta{
			{Name: "list_sjtu_curricula", Description: "按专业、学院、专业代码与入学年级查主修培养计划和学分要求。"},
			{Name: "get_sjtu_curriculum", Description: "查看各层级的最低学分、修读备注和关联课程组。"},
			{Name: "list_sjtu_curriculum_courses", Description: "查计划所列课程与建议修读学期，单独筛选课程组候选项。"},
			{Name: "list_sjtu_minors", Description: "按适用年级、专业名或代码查辅修目录与可查年级。"},
			{Name: "get_sjtu_minor_curriculum", Description: "按年级与辅修代码查课程分组、学分要求与课程性质。"},
		},
	}
}
