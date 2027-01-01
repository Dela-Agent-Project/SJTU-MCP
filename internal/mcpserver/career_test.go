package mcpserver

import "testing"

func TestCareerToolErrors(t *testing.T) {
	checkToolErrors(t, []toolErrorCase{
		{"list_sjtu_career_events", map[string]any{"kind": "other"}, "参数无效"},
		{"list_sjtu_career_events", map[string]any{"page": 0}, "参数无效"},
		{"search_sjtu_job_postings", map[string]any{"kind": "talk"}, "参数无效"},
		{"search_sjtu_job_postings", map[string]any{"page": 0}, "参数无效"},
		{"get_sjtu_job_posting", map[string]any{"id": "../x"}, "参数无效"},
		{"get_sjtu_job_posting", map[string]any{"id": "123", "page": 0}, "参数无效"},
	})
}
