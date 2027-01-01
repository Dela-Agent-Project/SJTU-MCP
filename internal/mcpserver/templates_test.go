package mcpserver

import "testing"

func TestTemplatesToolErrors(t *testing.T) {
	checkToolErrors(t, []toolErrorCase{
		{"search_sjtu_templates", map[string]any{"category": "external"}, "参数无效"},
		{"search_sjtu_templates", map[string]any{"page": 0}, "参数无效"},
	})
}
