package mcpserver

import "github.com/Dela-Agent-Project/sjtu-mcp/internal/services/pan"

func addPanTools(server *toolSet, client *pan.Client) {
	addReadTool(server, "list_pan_directory", "交大云盘 · 浏览目录", "按路径列出本人交大云盘的文件与文件夹，根目录传 /。", client.List)
	addReadTool(server, "get_pan_info", "交大云盘 · 查询文件信息", "查看个人云盘指定路径的类型、大小和时间。", client.Info)
	addWriteTool(server, "download_pan_file", "交大云盘 · 下载文件", "经本人同意传 confirmSave=true，将云盘文件明文保存到本机，不覆盖同名文件。", false, client.Download)
	addWriteTool(server, "create_pan_directory", "交大云盘 · 新建目录", "在个人云盘新建目录，须本人在本机确认。", false, client.Mkdir)
	addWriteTool(server, "upload_pan_file", "交大云盘 · 上传文件", "上传本人指定的本机文件至云盘，分块传输。替换同名文件须明确指定 overwrite。须本人本机确认，勿自动重试。", true, client.Upload)

}
