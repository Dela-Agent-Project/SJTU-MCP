package mcpserver

import "testing"

func TestGraduateToolErrors(t *testing.T) {
	checkToolErrors(t, []toolErrorCase{
		{"search_sjtu_graduate_forms", map[string]any{"page": 0}, "参数无效"},
		{"search_sjtu_graduate_forms", map[string]any{"category": "work"}, "参数无效"},
	})
}
