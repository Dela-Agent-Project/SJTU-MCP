package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/teaching"
)

func teachingDescription(name, description string) string {
	return "适用身份为" + core.TeachingRoleLabel(teaching.TeachingToolRoles(name)) + "。" + description
}

func addTeachingTool[In any](server *toolSet, name, title, description string, run func(context.Context, In) (map[string]any, error)) {
	addTool(server, &mcp.Tool{
		Name:        name,
		Title:       title,
		Description: teachingDescription(name, description),
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: name != "download_plan", DestructiveHint: boolPtr(false), OpenWorldHint: boolPtr(true)},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		data, err := run(ctx, in)
		if err != nil {
			res, _ := errResult(err)
			return res, nil, nil
		}
		return nil, data, nil
	})
}

func addTeachingTools(server *toolSet, client *teaching.Client) {
	const (
		timetable         = "get_sjtu_timetable"
		freePeriods       = "list_sjtu_free_periods"
		timetableCalendar = "export_sjtu_timetable_calendar"
		examCalendar      = "export_sjtu_exam_calendar"
	)
	const timetableSource = "按本机教务网登录身份选择课表，教师查本人本科授课安排。学生可传 graduate=true 指定研究生平台。"
	addTool(server, &mcp.Tool{
		Name:        timetable,
		Title:       "交大学生与教师课表",
		Description: teachingDescription(timetable, "仅在用户希望查询本人课表时调用。"+timetableSource+"按学期、周次、星期或上海日期筛选课程、教师、时间和地点。用 date 查单日时，遇校级放假或调课须同时说明 adjustment 里的通知。items 是当天原记录，adjustment.items 是另列的调课参考。请勿在对话中索取凭据。"),
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, DestructiveHint: boolPtr(false), OpenWorldHint: boolPtr(true)},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in teaching.TimetableQuery) (*mcp.CallToolResult, *teaching.Timetable, error) {
		data, err := client.FetchTimetable(ctx, in)
		if err != nil {
			res, _ := errResult(err)
			return res, nil, nil
		}
		return textResult(teaching.FormatTimetable(data)), data, nil
	})

	addReadTool(server, freePeriods, "交大学生与教师课表 · 未排课节次",
		teachingDescription(freePeriods, "仅在用户希望查本人课表空档时调用。"+timetableSource+"按上海日期列出第 1 至 12 节未排课的连续节次。校历收录的调课日取当天和参考课表的共同空档。应同时说明放假调课提示。考试、实践课、院系调整等另查，未排课不代表本人有空。"), client.FreePeriods)

	addCalendarTool(server, timetableCalendar, "交大学生与教师课表 · 导出日历",
		teachingDescription(timetableCalendar, "仅在用户明确要求保存课表日历后调用。"+timetableSource+"告知 .ics 会明文包含课名、时间、教室并取得本次确认，再传 confirmSave=true。文件只写入本机下载目录，导入后不会自动更新。指定周按周课表日期导出，all 按整学期周次推算，不含考试和单列的实践课。"), client.ExportTimetableCalendar)

	addCalendarTool(server, examCalendar, "考试安排 · 导出日历",
		teachingDescription(examCalendar, "仅在用户明确要求导出本科考试日历时调用（暂不支持研究生）。先告知本地 .ics 将明文保存课程名、考试时间和考场，取得本次确认后传 confirmSave=true。按学期导出已公布且有明确时间的考试。请告知未排时间和缺考场的条数，提醒导入后不会同步，考前核对教务网。"), client.ExportExamCalendar)

	addTeachingTool(server, "exam_schedule", "考试安排",
		"查询当前或指定学期本人的考试时间、考场和考核方式。默认按登录身份查询，传 graduate=true 可指定研究生平台。", client.ExamSchedule)
	addTeachingTool(server, "grades", "历史成绩",
		"查看本人成绩、学分及绩点，支持按学期筛选。仅在用户要求时查询。省略学期时查询所有学期，优先限定学期。", client.Grades)
	addTeachingTool(server, "grade_details", "成绩明细",
		"查询一门课的总评和各项成绩。先按学期列出课程，再传同页的 courseCode；若有多个教学班，传 className。", client.GradeDetails)
	addTeachingTool(server, "gpa", "GPA 与学积分",
		"按学校统计规则查询 GPA、学积分、排名和计入的课程。仅在用户要求时查询。起止学期均包含在内。", client.GPA)
	addTeachingTool(server, "study_progress", "修业进度",
		"查看各修业模块的学分要求、已获学分和课程修读状态。先列出模块，再按 module 查看课程。", client.StudyProgress)
	addTeachingTool(server, "training_plan", "培养计划",
		"按入学年份和专业或课程查询培养计划，可筛选建议修读学期。", client.TrainingPlan)
	addTeachingTool(server, "program_plans", "培养方案",
		"查询各专业培养方案、最低学分要求和可下载的原件。若专业不唯一，先从 majorChoices 中确认完整专业名。", client.ProgramPlans)
	addTeachingTool(server, "download_plan", "下载培养方案",
		"下载指定培养方案的 PDF 或 DOCX 原件到本机下载目录，不覆盖已有文件。仅在用户要求下载时调用。使用 program_plans 返回的 programId 及相同筛选和页码。单个文件最大 50 MiB。", client.DownloadPlan)
	addTeachingTool(server, "course_equivalences", "课程替代关系",
		"按课程名或代码查询学校公布的课程替代关系和启用状态。保留教务网的左右顺序与原始关系，不推断替代方向。", client.CourseEquivalences)
	addTeachingTool(server, "offerings", "开课信息",
		"按学期、课程、院系、年级或教学班查询官方开课信息。可筛选通识课。未指定学期时查询当前学期。", client.Offerings)
	addTeachingTool(server, "syllabi", "教学大纲搜索",
		"按学期和课程名称或代码搜索教学大纲，查看负责人。从结果中选择 syllabusId 供 syllabus 使用。", client.Syllabi)
	addTeachingTool(server, "syllabus", "教学大纲详情",
		"查看课程简介、考核方式、章节内容和教材。先用 syllabi 查询 syllabusId。", client.Syllabus)
	addTeachingTool(server, "teaching_progress", "教学进度",
		"按课程代码、教师、教学班或教学周查看教学进度记录。章节内容请用 syllabus。", client.TeachingProgress)
}
