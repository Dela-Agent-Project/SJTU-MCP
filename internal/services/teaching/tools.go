package teaching

import (
	"slices"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

type Client struct{ account.Session }

// Meta lists the tools offered by this service.
func Meta() shared.ServiceMeta {
	meta := shared.ServiceMeta{
		ID:      core.ServiceTeaching,
		Group:   "账号服务",
		Name:    core.ServiceNames[core.ServiceTeaching],
		Tags:    "学生与教师课表 · 考试 · 成绩与学业 · 开课信息",
		Summary: "用 jAccount 选择本科生、研究生或教师身份登录。教师查本人授课课表，学生按身份查课表和考试。成绩和修业进度仅支持本科生。",
		Tools: []shared.ToolMeta{
			{Name: "get_sjtu_timetable", Description: "按学期、教学周、星期或日期查本人课表。教师课表显示本人授课安排，学生可查本科或研究生课表。按日期查时另列已知放假通知和调课参考。"},
			{Name: "list_sjtu_free_periods", Description: "查看教师课表、本科课表或研究生课表中本人未排课的连续节次。已知调课日取当天和参考课表的共同空档。"},
			{Name: "export_sjtu_timetable_calendar", Description: "确认后在本机将教师课表、本科课表或研究生课表保存为明文 .ics 日历，可选本周、指定周或整学期。"},
			{Name: "exam_schedule", Description: "按登录身份查询当前或指定学期已公布的本科或研究生考试时间、考场和考核方式。"},
			{Name: "export_sjtu_exam_calendar", Description: "经确认，在本机明文保存指定学期的本科考试日历。时间待定的考试单独计数。"},
			{Name: "grades", Description: "查看本人成绩、学分及绩点，支持按学期筛选。"},
			{Name: "grade_details", Description: "查询一门课的总评和各项成绩。"},
			{Name: "gpa", Description: "按学校统计规则查询 GPA、学积分、排名和计入的课程。"},
			{Name: "study_progress", Description: "查看各修业模块的学分要求、已获学分和课程修读状态。"},
			{Name: "training_plan", Description: "按入学年份和专业或课程查询培养计划，可筛选建议修读学期。"},
			{Name: "program_plans", Description: "查询各专业培养方案、最低学分要求和可下载的原件。"},
			{Name: "download_plan", Description: "下载指定培养方案的 PDF 或 DOCX 原件到本机下载目录，不覆盖已有文件。"},
			{Name: "course_equivalences", Description: "按课程名或代码查询学校公布的课程替代关系和启用状态。"},
			{Name: "offerings", Description: "按学期、课程、院系、年级或教学班查询官方开课信息。"},
			{Name: "syllabi", Description: "按学期和课程名称或代码搜索教学大纲，查看负责人。"},
			{Name: "syllabus", Description: "查看课程简介、考核方式、章节内容和教材。"},
			{Name: "teaching_progress", Description: "按课程代码、教师、教学班或教学周查看教学进度记录。"},
		},
	}
	for i, tool := range meta.Tools {
		roles := TeachingToolRoles(tool.Name)
		meta.Tools[i].Roles = roles
		meta.Tools[i].StudentOnly = !slices.Contains(roles, core.RoleTeacher)
	}
	return meta
}
