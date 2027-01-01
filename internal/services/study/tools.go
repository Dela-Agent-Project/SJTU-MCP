package study

import "github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"

type Client struct{ shared.Public }

// Meta lists the tools offered by this service.
func Meta() shared.ServiceMeta {
	return shared.ServiceMeta{
		ID:    "study",
		Group: "学习空间",
		Name:  "自习教室",
		Tags:  "教学楼 · 教室号 · 上报人数",
		Tools: []shared.ToolMeta{
			{Name: "list_sjtu_study_rooms", Description: "按楼名或房间号查自习教室。人数缺少统计时间，找空教室时请现场核实。"},
		},
	}
}
