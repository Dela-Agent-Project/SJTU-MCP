package mcpserver

import (
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/study"
)

func addStudyTools(server *toolSet, public shared.Public) {
	client := &study.Client{Public: public}
	addReadTool(server, "list_sjtu_study_rooms", "自习教室 · 楼栋与教室",
		"查交大电子地图数据源列出的自习教室和上报人数，buildings 给出筛选前各楼教室数。checkedAt 是查询时间，来源未注明统计时间，不能推断可用空座、开门状态或未来安排。", client.StudyRooms)
}
