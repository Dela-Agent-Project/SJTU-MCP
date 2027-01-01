package cli

import (
	"context"
	"io"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/jwc"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

var jwcCommand = serviceCommand{
	name:    "jwc",
	summary: "查教务处通知、办事指南与校历（无需登录）",
	help: `sjtu-mcp jwc  教务处公开信息（无需登录）
  jwc week [--date today|tomorrow|YYYY-MM-DD]
    离线查看周次、考试期、寒暑假和调课。默认上海今天，覆盖 2025-09-15 至 2027-09-05
  jwc calendar [--year 2025-2026|2026-2027]
    按日期列出整学年的学期、考试期、假期和调课。默认上海当前学年
  jwc list [--category 栏目] [--query 关键词] [--page 页码]
    通知：notices 通知通告（默认）、teaching 教学运行、registration 注册学务、general 通识教育
    指南：records 学籍学业、courses 专业、通识、课程、exams 选课考试论文、practice 实验实践
    校历：calendar 历年校历。关键词只筛选当页站内文章标题。
  jwc read --id <列表中的完整编号>
    读取教务处正文及相关附件链接
  --json  输出结构化数据`,
	run: bindCommand((*services.Client).Public, runJWC),
}

func runJWC(ctx context.Context, public shared.Public, action string, rest []string, out io.Writer) error {
	client := &jwc.Client{Public: public}
	switch action {
	case "calendar":
		pf, err := parseQueryFlags(rest, "year")
		if err != nil {
			return err
		}
		q := jwc.AcademicCalendarQuery{}
		if year, ok := pf.values["year"]; ok {
			q.Year = &year
		}
		data, text, err := client.AcademicCalendar(q)
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "week":
		pf, err := parseQueryFlags(rest, "date")
		if err != nil {
			return err
		}
		q := jwc.TeachingWeekQuery{}
		if date, ok := pf.values["date"]; ok {
			q.Date = &date
		}
		data, text, err := client.TeachingWeek(q)
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "list":
		pf, page, err := parseListFlags(rest, "category")
		if err != nil {
			return err
		}
		data, text, err := client.ListJWCNotices(ctx, jwc.JWCQuery{Category: pf.values["category"], Query: pf.values["query"], Page: page})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "read":
		pf, err := parseQueryFlags(rest, "id")
		if err != nil {
			return err
		}
		data, text, err := client.ReadJWCNotice(ctx, jwc.JWCReadQuery{ID: pf.values["id"]})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	default:
		return core.NewFailure(core.ErrUsage)
	}
}
