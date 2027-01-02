package jwb

import "github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"

func Meta() shared.ServiceMeta {
	return shared.ServiceMeta{
		ID: "jwb", Group: "账号服务", Name: "交我办",
		Tags: "独立登录 · InfoPlus 预填和暂存", Summary: "在后台查看、校验和预填支持的表单，暂存后由本人核对并提交。",
		Tools: []shared.ToolMeta{
			{Name: "access_sjtu_jwb_form", Description: "本人在独立窗口登录后可打开事项、确认开始办理或释放当前表单。用 sjtu-mcp jwb logout 单独退出。"},
			{Name: "inspect_sjtu_jwb_form", Description: "查看表单字段、选项和已填状态，不返回原值。"},
			{Name: "preview_sjtu_jwb_form", Description: "预览拟填值并检查格式和缺项，不改动表单。"},
			{Name: "fill_sjtu_jwb_form", Description: "预填指定字段，可能触发页面联动。"},
			{Name: "save_sjtu_jwb_draft", Description: "暂存到交我办待办并回读核对，不提交。"},
		},
	}
}
