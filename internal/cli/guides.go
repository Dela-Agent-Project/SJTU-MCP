package cli

import (
	"context"
	"io"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/guides"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

var guidesCommand = serviceCommand{
	name:    "guides",
	summary: "搜索课程笔记、SJTU Wiki 和交大生存手册的目录（无需登录）",
	help: `sjtu-mcp guides  学生社区经验目录（无需登录）
  guides notes [--category all|math|cs|ai|ee|physics|general] [--query 课程号或名称] [--page 页码]
    本机检索学生公开分享的往年课程笔记，返回 GitHub 来源链接。试试 guides notes --query 高数
  guides search [--query 关键词] [--source wiki|manual] [--page 页码]
    例如 guides search --query "本科生 选课" --source wiki
    默认搜索两份目录，返回标题、上级栏目和原文链接。政策请核对校方最新通知
  --json  输出结构化数据`,
	run: bindCommand((*services.Client).Public, runGuides),
}

func runGuides(ctx context.Context, public shared.Public, action string, rest []string, out io.Writer) error {
	client := &guides.Client{Public: public}
	switch action {
	case "notes", "search":
		key := "source"
		if action == "notes" {
			key = "category"
		}
		pf, page, err := parseListFlags(rest, key)
		if err != nil {
			return err
		}
		var data *shared.StudentGuidesPage
		var text string
		if action == "notes" {
			data, text, err = guides.SearchCourseNotes(guides.CourseNotesQuery{Category: pf.values["category"], Query: pf.values["query"], Page: optionalPage(page)})
		} else {
			data, text, err = client.SearchStudentGuides(ctx, guides.StudentGuidesQuery{Source: pf.values["source"], Query: pf.values["query"], Page: optionalPage(page)})
		}
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	default:
		return core.NewFailure(core.ErrUsage)
	}
}
