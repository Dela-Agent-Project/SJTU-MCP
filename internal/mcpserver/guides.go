package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/guides"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

func addGuidesTools(server *toolSet, public shared.Public) {
	client := &guides.Client{Public: public}
	addTool(server, &mcp.Tool{
		Name: "search_sjtu_course_notes", Title: "学生社区 · 往年课程笔记",
		Description: "按课程号、名称或学科离线检索学生公开分享的笔记与复习目录。只返回来源和 GitHub 原文链接。旧课号和内容需对照本学期大纲。",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, DestructiveHint: boolPtr(false), OpenWorldHint: boolPtr(false)},
	}, func(_ context.Context, _ *mcp.CallToolRequest, q guides.CourseNotesQuery) (*mcp.CallToolResult, *shared.StudentGuidesPage, error) {
		data, text, err := guides.SearchCourseNotes(q)
		if err != nil {
			res, _ := errResult(err)
			return res, nil, nil
		}
		return textResult(text), data, nil
	})
	addReadTool(server, "search_sjtu_student_guides", "学生社区 · 校园经验目录",
		"在 SJTU Wiki 与《交大生存手册》的目录中按标题及上级章节检索选课、宿舍、保研等主题，返回来源和原文链接。只查目录，社区经验可能过时，请用校方资料核实当前政策。", client.SearchStudentGuides)
}
