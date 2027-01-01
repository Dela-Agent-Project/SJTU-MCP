package mcpserver

import "testing"

func TestCurriculumToolErrors(t *testing.T) {
	checkToolErrors(t, []toolErrorCase{
		{"list_sjtu_curricula", map[string]any{"cohort": "202x"}, "参数无效"},
		{"list_sjtu_curricula", map[string]any{"page": 0}, "参数无效"},
		{"list_sjtu_minors", map[string]any{"cohort": "all"}, "参数无效"},
		{"get_sjtu_minor_curriculum", map[string]any{"cohort": "2025", "code": "../me"}, "参数无效"},
		{"get_sjtu_curriculum", map[string]any{"id": "../me"}, "参数无效"},
		{"list_sjtu_curriculum_courses", map[string]any{"id": "4E34A4CBEA26FFC1E065F8163EE1DCCC", "scope": "registered"}, "参数无效"},
		{"list_sjtu_curriculum_courses", map[string]any{"id": "4E34A4CBEA26FFC1E065F8163EE1DCCC", "page": 0}, "参数无效"},
	})
}
