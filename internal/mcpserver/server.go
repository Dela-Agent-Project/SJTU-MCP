package mcpserver

import (
	"context"
	"encoding/json"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
)

func boolPtr(v bool) *bool { return &v }

func textResult(text string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: text}},
	}
}

func errResult(err error) (*mcp.CallToolResult, error) {
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{&mcp.TextContent{Text: core.SafeFailure(err).Message}},
	}, nil
}

func addReadTool[In, Out any](server *toolSet, name, title, description string, run func(context.Context, In) (Out, string, error)) {
	addTool(server, &mcp.Tool{
		Name: name, Title: title, Description: description,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, DestructiveHint: boolPtr(false), OpenWorldHint: boolPtr(true)},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		data, text, err := run(ctx, in)
		if err != nil {
			res, _ := errResult(err)
			return res, nil, nil
		}
		return textResult(text), data, nil
	})
}

func addWriteTool[In, Out any](server *toolSet, name, title, description string, destructive bool, run func(context.Context, In) (*Out, string, error)) {
	addTool(server, &mcp.Tool{
		Name: name, Title: title, Description: description,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: false, DestructiveHint: boolPtr(destructive), OpenWorldHint: boolPtr(true)},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, q In) (*mcp.CallToolResult, *Out, error) {
		data, text, err := run(ctx, q)
		if err != nil {
			res, _ := errResult(err)
			return res, nil, nil
		}
		return textResult(text), data, nil
	})
}

func addCalendarTool[In any](server *toolSet, name, title, description string, run func(context.Context, In) (*account.CalendarExport, string, error)) {
	addTool(server, &mcp.Tool{
		Name: name, Title: title, Description: description,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: false, DestructiveHint: boolPtr(false), OpenWorldHint: boolPtr(true)},
	}, func(ctx context.Context, req *mcp.CallToolRequest, q In) (*mcp.CallToolResult, *account.CalendarExport, error) {
		// Typed decoding alone cannot distinguish a missing filter from
		// course=0, which would otherwise export every active course.
		var supplied map[string]any
		if err := json.Unmarshal(req.Params.Arguments, &supplied); err != nil {
			res, _ := errResult(core.NewFailure(core.ErrUsage))
			return res, nil, nil
		}
		for _, value := range supplied {
			if value == nil || value == "" || value == float64(0) {
				res, _ := errResult(core.NewFailure(core.ErrUsage))
				return res, nil, nil
			}
		}
		data, text, err := run(ctx, q)
		if err != nil {
			res, _ := errResult(err)
			return res, nil, nil
		}
		return textResult(text), data, nil
	})
}

// A nil selection preserves the existing full server. With a selection, only
// named tools reach the SDK. An unselected tool cannot be called by guessing its name.
type toolSet struct {
	dst     *mcp.Server
	allowed map[string]bool
}

func addTool[In, Out any](set *toolSet, tool *mcp.Tool, run mcp.ToolHandlerFor[In, Out]) {
	if set.allowed == nil || set.allowed[tool.Name] {
		mcp.AddTool(set.dst, tool, run)
	}
}

// NewServer constructs the sjtu-mcp server for the selected tool names.
func NewServer(svc *services.Client, allowed map[string]bool) *mcp.Server {
	server := &toolSet{allowed: allowed, dst: mcp.NewServer(&mcp.Implementation{
		Name:    core.AppName,
		Title:   core.DisplayName,
		Version: core.Version,
	}, nil)}

	public := svc.Public()
	addDirectoryTools(server)
	addTeachingTools(server, svc.Teaching())
	addJWCTools(server, public)
	addActivityTools(server, svc.Activity())
	addShareTools(server, svc.Share())
	addWJTools(server, svc.WJ())
	addPanTools(server, svc.Pan())
	addJWBTools(server)
	addCanvasTools(server, svc.Canvas())
	addJCourseTools(server, svc.JCourse())
	addShuiyuanTools(server, svc.Shuiyuan())
	addMailTools(server, svc.Mail())
	addNoticesTools(server, public)
	addNewsTools(server, public)
	addCurriculumTools(server, public)
	addGraduateTools(server, public)
	addTemplatesTools(server, public)
	addCareerTools(server, public)
	addLecturesTools(server, public)
	addMapTools(server, public)
	addLibraryTools(server, public)
	addStudyTools(server, public)
	addBusTools(server, public)
	addSportsTools(server, public)
	addDiningTools(server, public)
	addLogisticsTools(server, public)
	addSoftwareTools(server, public)
	addMirrorsTools(server, public)
	addITTools(server, public)
	addHPCTools(server, public)
	addGuidesTools(server, public)
	addGatesTools(server, public)
	return server.dst
}

// ServeStdio serves selected campus tools over standard input/output.
func ServeStdio(ctx context.Context, svc *services.Client, allowed map[string]bool) error {
	return NewServer(svc, allowed).Run(ctx, &mcp.StdioTransport{})
}
