package jwc

import "github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"

type Client struct{ shared.Public }

// Meta lists the tools offered by this service.
func Meta() shared.ServiceMeta {
	return shared.ServiceMeta{
		ID:    "jwc",
		Group: "教学与资讯",
		Name:  "教务处",
		Tags:  "上课时间 · 校历与调课 · 教学通知与指南",
		Tools: []shared.ToolMeta{
			{Name: "get_sjtu_class_times", Description: "查看各节次起止时间和晚上三节连上安排。"},
			{Name: "get_sjtu_teaching_week", Description: "按校历查指定日期的教学周、考试期、假期和调课通知。"},
			{Name: "get_sjtu_academic_calendar", Description: "看整学年校历、考试期、寒暑假和调课日期。"},
			{Name: "list_jwc_notices", Description: "按栏目和标题查看公开通知、指南或历年校历。"},
			{Name: "read_jwc_notice", Description: "阅读教务处正文，查看原文与附件链接。"},
		},
	}
}
