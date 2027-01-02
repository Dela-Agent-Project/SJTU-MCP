package canvas

import (
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

type Client struct{ account.Session }

// Meta lists the tools offered by this service.
func Meta() shared.ServiceMeta {
	return shared.ServiceMeta{
		ID:      core.ServiceCanvas,
		Group:   "账号服务",
		Name:    core.ServiceNames[core.ServiceCanvas],
		Tags:    "作业与反馈 · 章节 · 测验 · 课件 · 录播字幕与 AI 总结",
		Summary: "查课程大纲、考核设置、作业、测验和课件链接。个人访问令牌加密保存在本机。",
		Tools: []shared.ToolMeta{
			{Name: "list_canvas_courses", Description: "查看可访问的课程，按课程名、课程代码或学期筛选。"},
			{Name: "list_canvas_todo", Description: "查看本人在 Canvas 的待办事项、所属课程与截止时间。"},
			{Name: "list_canvas_videos", Description: "按课程和日期查课堂录播时间、教师、教室和录播编号。"},
			{Name: "list_canvas_video_views", Description: "查看指定课堂录播的可用机位编号和时长，不返回视频直链。"},
			{Name: "get_canvas_video_subtitles", Description: "按关键词或时间范围查看录播的机器转写字幕。"},
			{Name: "export_canvas_subtitles", Description: "确认后批量导出多场课堂录播的机器转写字幕为本机明文文件。"},
			{Name: "get_canvas_video_summary", Description: "查看课堂视频平台生成的分段总结和知识点大纲。"},
			{Name: "get_canvas_syllabus", Description: "阅读课程大纲文字，图片和附件请看原页。"},
			{Name: "list_canvas_assignment_groups", Description: "核对分组、舍弃规则及已启用的权重。最终考核方式以课程大纲为准。"},
			{Name: "get_canvas_assignment_summary", Description: "按状态统计全部作业及七天内到期数，不列标题和分数。"},
			{Name: "list_canvas_deadlines", Description: "按上海日期逐课查作业截止时间（DDL）和提交状态，单列未查到的课程。"},
			{Name: "export_canvas_deadline_calendar", Description: "确认后把有截止时间的作业导出为本机明文 .ics 日历。"},
			{Name: "list_canvas_missing_assignments", Description: "看 Canvas 标记的缺交作业，可筛选仍允许提交的项目。"},
			{Name: "list_canvas_assignments", Description: "查看课程作业、要求、截止时间和自己的提交状态。"},
			{Name: "get_canvas_assignment_requirements", Description: "查看单份作业的提交方式、文件格式、开放与关闭时间、评分标准和说明中的课程文件编号。"},
			{Name: "get_canvas_assignment_feedback", Description: "查看本人单份作业的提交状态、已公布评分、附件名和评语。"},
			{Name: "list_canvas_assignment_grades", Description: "仅在你要求查分时，列出指定课程已向你公布的作业分数和等级。"},
			{Name: "get_canvas_course_grades", Description: "仅在你要求查分时，查看指定课程在 Canvas 的当前与最终汇总成绩。"},
			{Name: "list_canvas_events", Description: "按日期查一门课的日历事件、时间和地点，可筛选标题和地点。"},
			{Name: "list_canvas_quizzes", Description: "查经典测验安排、限时与尝试次数设置。不进入答题或读取试题。"},
			{Name: "list_canvas_announcements", Description: "查看课程公告的标题、发布时间和正文。"},
			{Name: "list_canvas_recent_announcements", Description: "按时间查看多门课程近期的公告标题，单列未查到的课程编号。"},
			{Name: "list_canvas_discussions", Description: "列出主题、回复数与本人未读状态。不读取回复内容。"},
			{Name: "get_canvas_discussion", Description: "分页读取单个讨论主题的正文与嵌套回复，不暴露学号、邮箱或头像。"},
			{Name: "get_canvas_conversations", Description: "查看站内信列表或单条会话，保留未读状态，不暴露邮箱或头像。"},
			{Name: "list_canvas_folders", Description: "查看课程文件夹路径、父目录编号、直接子目录和文件计数。"},
			{Name: "list_canvas_files", Description: "按名称或所在文件夹查课件，获取对应的 Canvas 页面链接。"},
			{Name: "download_canvas_file", Description: "确认后保存一份课程课件或作业附件到本机，访问可能计入章节进度。"},
			{Name: "download_canvas_course", Description: "确认后按目录结构批量下载指定课程的可见课件到本机。"},
			{Name: "list_canvas_modules", Description: "按教师编排查看章节顺序和本人学习状态。"},
			{Name: "list_canvas_module_items", Description: "按章节查文件、作业、讨论和页面。"},
			{Name: "list_canvas_pages", Description: "按标题查课程页面目录和页面短名。"},
			{Name: "read_canvas_page", Description: "确认后读指定页面正文，Canvas 可能记为已查看并更新章节进度。"},
		},
	}
}
