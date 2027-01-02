package pan

import (
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

func Meta() shared.ServiceMeta {
	return shared.ServiceMeta{
		ID:      core.ServicePan,
		Name:    core.ServiceNames[core.ServicePan],
		Group:   "账号服务",
		Tags:    "个人文件 · 上传与下载",
		Summary: "查询本人云盘。上传和创建目录须本人在本机确认。",
		Tools: []shared.ToolMeta{
			{Name: "list_pan_directory", Description: "按路径列出本人交大云盘的文件与文件夹，根目录传 /。"},
			{Name: "get_pan_info", Description: "查看个人云盘指定路径的类型、大小和时间。"},
			{Name: "download_pan_file", Description: "经本人同意传 confirmSave=true，将云盘文件明文保存到本机，不覆盖同名文件。"},
			{Name: "create_pan_directory", Description: "在个人云盘新建目录，须本人在本机确认。"},
			{Name: "upload_pan_file", Description: "上传本人指定的本机文件至云盘，分块传输。替换同名文件须明确指定 overwrite。须本人本机确认，勿自动重试。"},
		},
	}
}
