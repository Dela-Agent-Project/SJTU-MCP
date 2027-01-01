package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/directory"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

func addDirectoryTools(server *toolSet) {
	type searchServicesIn struct {
		Query string `json:"query,omitempty" jsonschema:"分类、站名或用途，如 图书馆 查书、第二课堂、学生社区。空格分词，留空列出全部入口。"`
	}
	type searchServicesOut struct {
		Services []shared.DirectoryEntry `json:"services"`
	}
	addTool(server, &mcp.Tool{
		Name:        "search_sjtu_services",
		Title:       "交大校园服务入口查询",
		Description: "在本地按分类、站名或用途查交大网站和学生社区网址。只返回入口与分类，个人课表、作业或成绩请用对应查询工具。",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, DestructiveHint: boolPtr(false), OpenWorldHint: boolPtr(false)},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in searchServicesIn) (*mcp.CallToolResult, searchServicesOut, error) {
		list := directory.SearchDirectory(in.Query)
		return textResult(shared.FormatDirectory(list)), searchServicesOut{Services: list}, nil
	})
}
