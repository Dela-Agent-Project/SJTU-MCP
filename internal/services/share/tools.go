package share

import (
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

type Client struct{ account.Session }

// Meta lists the tools offered by this service.
func Meta() shared.ServiceMeta {
	return shared.ServiceMeta{
		ID: core.ServiceShare, Group: "账号服务", Name: core.ServiceNames[core.ServiceShare],
		Tags: "课程 · 往年资料 · 赞踩与评论 · 积分兑换 · 下载", Summary: "查资料、评价、本人积分和记录，按用户要求兑换或下载。",
		Tools: []shared.ToolMeta{
			{Name: "get_sjtu_share_points", Description: "查看本人当前积分余额。"},
			{Name: "list_sjtu_share_my_records", Description: "分页查本人已兑换资料、上传资料和积分流水。"},
			{Name: "search_sjtu_share_courses", Description: "按实际课名或课号检索课程，最多 50 项。"},
			{Name: "list_sjtu_share_materials", Description: "按教师、资料名、类型和班级筛选，查看标价、赞踩和评论数。"},
			{Name: "get_sjtu_share_material_feedback", Description: "查看单份资料的点赞数、点踩数、评论正文和回复，无需兑换。"},
			{Name: "purchase_sjtu_share_material", Description: "按用户同意的标价直接兑换一份资料，可能扣除积分。"},
			{Name: "download_sjtu_share_material", Description: "将一份已拥有的资料保存到指定位置或默认目录，不会自动兑换。"},
		},
	}
}
