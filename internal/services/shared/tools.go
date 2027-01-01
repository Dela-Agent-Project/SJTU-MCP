package shared

import "github.com/Dela-Agent-Project/sjtu-mcp/internal/core"

// ToolMeta pairs the registered MCP name with a short description for the shared catalog.
type ToolMeta struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	StudentOnly bool     `json:"studentOnly,omitempty"`
	NoLogin     bool     `json:"noLogin,omitempty"` // An offline tool within an account service.
	Roles       []string `json:"roles,omitempty"`
}

// ServiceMeta describes a service shared by the GUI and command line.
type ServiceMeta struct {
	ID      core.Service `json:"id"`
	Group   string       `json:"group,omitempty"`
	Name    string       `json:"name"`
	Tags    string       `json:"tags"`
	Summary string       `json:"summary"`
	Tools   []ToolMeta   `json:"tools"`
}
