package mcpserver

import "testing"

func TestNoticesToolErrors(t *testing.T) {
	checkToolErrors(t, []toolErrorCase{
		{"list_sjtu_recent_notices", map[string]any{"days": 0}, "参数无效"},
		{"list_sjtu_recent_notices", map[string]any{"days": 91}, "参数无效"},
	})
}
