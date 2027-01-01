package mcpserver

import "testing"

func TestShuiyuanToolErrors(t *testing.T) {
	checkToolErrors(t, []toolErrorCase{
		{"list_shuiyuan_categories", map[string]any{}, "login shuiyuan"},
	})
}
