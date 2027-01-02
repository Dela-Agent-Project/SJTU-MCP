package mcpserver

import "testing"

func TestLibraryBorrowingToolErrors(t *testing.T) {
	checkToolErrors(t, []toolErrorCase{
		{"get_sjtu_library_borrowing_rules", map[string]any{"query": "\n"}, "参数无效"},
	})
}
