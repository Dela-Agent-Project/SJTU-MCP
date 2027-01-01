package mcpserver

import "testing"

func TestBusToolErrors(t *testing.T) {
	checkToolErrors(t, []toolErrorCase{
		{"get_sjtu_bus_routes", map[string]any{"from": "包图", "to": "包玉刚图书馆"}, "参数无效"},
	})
}
