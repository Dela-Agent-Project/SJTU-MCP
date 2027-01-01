package mcpserver

import (
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/curriculum"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

func addCurriculumTools(server *toolSet, public shared.Public) {
	client := &curriculum.Client{Public: public}
	addReadTool(server, "list_sjtu_curricula", "公开培养计划 · 主修专业目录",
		"按适用年级和专业名称、学院或专业代码查本科主修计划、要求学分和链接。条件会发给校方公开目录，无需登录。个人修读进度用 study_progress。", client.ListCurricula)
	addReadTool(server, "get_sjtu_curriculum", "公开培养计划 · 课程模块与学分",
		"用 list_sjtu_curricula 返回的 id 查看各层级课程模块、最低学分、备注和关联课程组。上下级学分不能直接相加。实际毕业要求请核对学院规定。", client.GetCurriculum)
	addReadTool(server, "list_sjtu_curriculum_courses", "公开培养计划 · 课程与候选项",
		"用 list_sjtu_curricula 返回的 id 查计划中的课号、课程名称、建议修读学期和学分。默认查计划条目，scope=group 只查关联课程组候选。选修条件还需用 get_sjtu_curriculum 核对。", client.ListCurriculumCourses)
	addReadTool(server, "list_sjtu_minors", "公开培养计划 · 辅修专业目录",
		"列出学校公开的辅修年级。在本机按名称或代码筛选指定年级的辅修专业，默认取最新公布年级。报名资格与名额请看当年教务处通知。", client.ListMinors)
	addReadTool(server, "get_sjtu_minor_curriculum", "公开培养计划 · 辅修课程要求",
		"用 list_sjtu_minors 返回的同一年级与代码查辅修计划。按校方分组列出各组要求、课号、名称、学分与课程性质。", client.GetMinorCurriculum)
}
