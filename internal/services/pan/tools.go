package pan

import (
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

type Client struct{ account.Session }

func Meta() shared.ServiceMeta {
	return shared.ServiceMeta{
		ID:      core.ServicePan,
		Group:   "账号服务",
		Name:    core.ServiceNames[core.ServicePan],
		Tags:    "个人网盘 · 文件浏览 · 下载 · 上传 · 建目录",
		Summary: "浏览本人交大云盘目录、查看元数据、下载文件（不限大小）、新建目录及上传或覆盖文件。",
		Tools: []shared.ToolMeta{
			{Name: "list_pan_directory", Description: "列出本人交大云盘指定目录下的文件和子目录。"},
			{Name: "get_pan_info", Description: "查看本人交大云盘指定文件或目录的元数据信息。"},
			{Name: "download_pan_file", Description: "确认后将交大云盘指定文件流式下载到本机下载目录（不限制文件大小，默认不覆盖）。"},
			{Name: "create_pan_directory", Description: "在本人交大云盘指定路径创建新目录（冲突时默认不覆盖）。"},
			{Name: "upload_pan_file", Description: "将本机普通文件分块上传至交大云盘指定路径，可选是否覆盖同名文件。"},
		},
	}
}
