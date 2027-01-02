package mcpserver

import "testing"

func TestJCourseToolErrors(t *testing.T) {
	checkToolErrors(t, []toolErrorCase{
		{"search_jcourse_courses", map[string]any{}, "login jcourse"},
		{"list_my_jcourse_reviews", map[string]any{"rating": 3, "orderBy": "updated_at"}, "login jcourse"},
		{"list_my_jcourse_reviews", map[string]any{"rating": 0}, "参数无效"},
		{"get_my_jcourse_points", map[string]any{}, "login jcourse"},
		{"get_my_jcourse_points", map[string]any{"limit": 0}, "参数无效"},
		{"list_my_jcourse_courses", map[string]any{"kind": "ignored", "limit": 0}, "参数无效"},
		{"list_my_jcourse_courses", map[string]any{"kind": "followed", "page": 0}, "参数无效"},
		{"list_my_jcourse_courses", map[string]any{"kind": "enrolled", "semester": "2025-2026-1"}, "login jcourse"},
		{"list_jcourse_filters", map[string]any{"scope": "teachers"}, "login jcourse"},
		{"search_jcourse_courses", map[string]any{"query": "数学", "teacher": 23, "categories": []string{"CORE", "ELECTIVE"}, "hasReview": false, "credit": 2.5}, "login jcourse"},
		{"search_jcourse_teachers", map[string]any{"title": "教授"}, "login jcourse"},
		{"get_jcourse_teacher", map[string]any{"teacher": 0}, "参数无效"},
		{"get_jcourse_teacher", map[string]any{"teacher": 17}, "login jcourse"},
		{"list_jcourse_announcements", map[string]any{}, "login jcourse"},
		{"list_jcourse_hot_courses", map[string]any{"period": "month", "limit": 3}, "login jcourse"},
		{"list_jcourse_hot_courses", map[string]any{"limit": 0}, "参数无效"},
		{"get_jcourse_review_trend", map[string]any{"course": 42}, "login jcourse"},
		{"list_jcourse_filters", map[string]any{"scope": "reviews", "course": 42}, "login jcourse"},
		{"list_jcourse_reviews", map[string]any{"course": 42, "rating": 5, "orderBy": "like_count"}, "login jcourse"},
		{"search_jcourse_reviews", map[string]any{"followedOnly": true, "query": "项目", "orderBy": "created_at"}, "login jcourse"},
		{"get_jcourse_review", map[string]any{"id": 72}, "login jcourse"},
	})
}
