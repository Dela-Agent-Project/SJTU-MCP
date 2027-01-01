package mcpserver

import (
	campusmap "github.com/Dela-Agent-Project/sjtu-mcp/internal/services/map"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

func addMapTools(server *toolSet, public shared.Public) {
	client := &campusmap.Client{Public: public}
	addReadTool(server, "search_sjtu_places", "校园地图 · 地点搜索",
		"通过交大电子地图查指定校区的地点与设施，如教学楼、食堂、校门。只发送公开地点关键词。同名地点可能属于不同类别，选好后用 get_sjtu_place 查详情。", client.SearchPlaces)
	addReadTool(server, "get_sjtu_place", "校园地图 · 地点详情",
		"用 search_sjtu_places 返回的 id 查看地址、地图标注的常规时段或简介。sections 只列地图单独标注的部分餐厅。实时开放与拥挤情况请另行核对。", client.GetPlace)
}
