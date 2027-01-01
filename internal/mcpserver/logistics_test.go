package mcpserver

import "testing"

func TestLogisticsToolErrors(t *testing.T) {
	checkToolErrors(t, []toolErrorCase{
		{"search_sjtu_logistics_notices", map[string]any{"page": 0}, "参数无效"},
		{"search_sjtu_logistics_notices", map[string]any{"before": "2026-02-29"}, "参数无效"},
	})
}
