package wj

import (
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

type Client struct{ account.Session }

func Meta() shared.ServiceMeta {
	return shared.ServiceMeta{
		ID: core.ServiceWJ, Group: "账号服务", Name: core.ServiceNames[core.ServiceWJ],
		Tags: "本人问卷 · 审核 · 发布 · 回收数", Summary: "可新建线上草稿、核对并发布问卷。可查询回收数和选项统计，不读取个人答卷。",
		Tools: []shared.ToolMeta{
			{Name: "list_sjtu_questionnaires", Description: "按标题筛选本人创建的问卷，查看发布状态和回收数。"},
			{Name: "get_sjtu_questionnaire", Description: "查看本人指定问卷的状态、编辑页和预览链接。"},
			{Name: "get_sjtu_questionnaire_choice_stats", Description: "查询本人问卷前 20 道基础选择题的选项统计，不读取单份答卷。"},
			{Name: "create_sjtu_questionnaire_draft", Description: "直接新建一份线上草稿，回读题目和填写设置，不发布。"},
			{Name: "review_sjtu_questionnaire", Description: "获取本人未发布、无答卷的基础问卷审核稿和版本。"},
			{Name: "publish_sjtu_questionnaire", Description: "发布本人问卷并返回填写链接，可限定发布版本。"},
			{Name: "preview_sjtu_questionnaire_draft", NoLogin: true, Description: "本地检查填空、单选、多选题和显示条件，生成审核稿，不登录、不上传。"},
		},
	}
}
