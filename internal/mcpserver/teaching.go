package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
)

func addTeachingTool[In any](server *toolSet, name, title, description string, run func(context.Context, In) (map[string]any, error)) {
	addTool(server, &mcp.Tool{
		Name:        name,
		Title:       title,
		Description: description,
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

func addTeachingTools(server *toolSet, svc *services.Client) {
	addTeachingTool(server, "exam_schedule", "考试安排",
		"查询当前或指定学期已公布的考试时间、校区、考场和考核方式。未指定学期时查询当前学期；研究生传 graduate=true 查询研究生应用管理平台的本人考试。", svc.ExamSchedule)
	addTeachingTool(server, "grades", "历史成绩",
		"查看本人成绩、学分及绩点，支持按学期筛选。仅在用户要求时查询。省略学期时查询所有学期，优先限定学期。", svc.Grades)
	addTeachingTool(server, "grade_details", "成绩明细",
		"查询一门课的总评和各项成绩。先按学期列出课程，再传同页的 courseCode；若有多个教学班，传 className。", svc.GradeDetails)
	addTeachingTool(server, "gpa", "GPA 与学积分",
		"按学校统计规则查询 GPA、学积分、排名和计入的课程。仅在用户要求时查询。起止学期均包含在内。", svc.GPA)
	addTeachingTool(server, "study_progress", "修业进度",
		"查看各修业模块的学分要求、已获学分和课程修读状态。先列出模块，再按 module 查看课程。", svc.StudyProgress)
	addTeachingTool(server, "training_plan", "培养计划",
		"按入学年份和专业或课程查询培养计划，可筛选建议修读学期。", svc.TrainingPlan)
	addTeachingTool(server, "program_plans", "培养方案",
		"查询各专业培养方案、最低学分要求和可下载的原件。若专业不唯一，先从 majorChoices 中确认完整专业名。", svc.ProgramPlans)
	addTeachingTool(server, "download_plan", "下载培养方案",
		"下载指定培养方案的 PDF 或 DOCX 原件到本机下载目录，不覆盖已有文件。仅在用户要求下载时调用。使用 program_plans 返回的 programId 及相同筛选和页码。单个文件最大 50 MiB。", svc.DownloadPlan)
	addTeachingTool(server, "course_equivalences", "课程替代关系",
		"按课程名或代码查询学校公布的课程替代关系和启用状态。保留教务网的左右顺序与原始关系，不推断替代方向。", svc.CourseEquivalences)
	addTeachingTool(server, "offerings", "开课信息",
		"按学期、课程、院系、年级或教学班查询官方开课信息。可筛选通识课。未指定学期时查询当前学期。", svc.Offerings)
	addTeachingTool(server, "syllabi", "教学大纲搜索",
		"按学期和课程名称或代码搜索教学大纲，查看负责人。从结果中选择 syllabusId 供 syllabus 使用。", svc.Syllabi)
	addTeachingTool(server, "syllabus", "教学大纲详情",
		"查看课程简介、考核方式、章节内容和教材。先用 syllabi 查询 syllabusId。", svc.Syllabus)
	addTeachingTool(server, "teaching_progress", "教学进度",
		"按课程代码、教师、教学班或教学周查看教学进度记录。章节内容请用 syllabus。", svc.TeachingProgress)
}
