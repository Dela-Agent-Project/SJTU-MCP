package mcpserver

import "testing"

func TestLibraryCatalogToolErrors(t *testing.T) {
	checkToolErrors(t, []toolErrorCase{
		{"search_sjtu_library_books", map[string]any{"query": ""}, "参数无效"},
		{"get_sjtu_library_holdings", map[string]any{"id": "secret-marker"}, "参数无效"},
	})
}
