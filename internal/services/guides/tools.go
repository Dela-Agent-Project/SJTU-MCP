package guides

import "github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"

type Client struct{ shared.Public }

// Meta lists the tools offered by this service.
func Meta() shared.ServiceMeta {
	return shared.ServiceMeta{
		ID:    "guides",
		Group: "学生社区",
		Name:  "课程笔记与校园经验",
		Tags:  "课程笔记 · SJTU Wiki · 交大生存手册",
		Tools: []shared.ToolMeta{
			{Name: "search_sjtu_course_notes", Description: "按学科、课程号或名称离线查学生公开分享的往年笔记。"},
			{Name: "search_sjtu_student_guides", Description: "查 SJTU Wiki 和交大生存手册的章节与原文链接。现行政策请以学校通知为准。"},
		},
	}
}
