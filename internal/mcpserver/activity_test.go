package mcpserver

import "testing"

func TestActivityToolErrors(t *testing.T) {
	checkToolErrors(t, []toolErrorCase{
		{"list_sjtu_activity_types", map[string]any{}, "login activity"},
		{"list_sjtu_activities", map[string]any{"available": true}, "login activity"},
		{"list_sjtu_activities", map[string]any{"page": 0}, "参数无效"},
		{"get_sjtu_activity", map[string]any{"id": 2}, "login activity"},
	})
}
