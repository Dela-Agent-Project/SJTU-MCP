package mcpserver

import "testing"

func TestMailToolErrors(t *testing.T) {
	checkToolErrors(t, []toolErrorCase{
		{"list_sjtu_mail_folders", map[string]any{}, "login mail"},
		{"count_sjtu_mail", map[string]any{"flagged": true, "unread": true, "subject": "通知"}, "login mail"},
		{"count_sjtu_mail", map[string]any{"before": "2026-02-30"}, "参数无效"},
		{"search_sjtu_mail", map[string]any{"flagged": true, "from": "test", "limit": 3}, "login mail"},
	})
}
