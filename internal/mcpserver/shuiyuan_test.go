package mcpserver

import "testing"

func TestShuiyuanToolErrors(t *testing.T) {
	checkToolErrors(t, []toolErrorCase{
		{"list_shuiyuan_categories", map[string]any{}, "login shuiyuan"},
		{"list_shuiyuan_tags", map[string]any{}, "login shuiyuan"},
		{"list_shuiyuan_topics", map[string]any{"category": 1, "tag": "经验分享"}, "参数无效"},
		{"list_shuiyuan_topics", map[string]any{"tag": "a/b"}, "参数无效"},
		{"list_shuiyuan_bookmarks", map[string]any{}, "login shuiyuan"},
		{"list_shuiyuan_notifications", map[string]any{"unreadOnly": true}, "login shuiyuan"},
		{"list_shuiyuan_notifications", map[string]any{"limit": 31}, "参数无效"},
	})
}
