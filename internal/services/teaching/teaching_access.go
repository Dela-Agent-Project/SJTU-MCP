package teaching

import (
	"context"
	"slices"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

// teachingAccess is shared by discovery and execution. Only these operations
// can use a one-off graduate query without changing the saved login.
func teachingAccess(name string) (roles []string, graduateOverride bool) {
	switch name {
	case "get_sjtu_timetable", "list_sjtu_free_periods", "export_sjtu_timetable_calendar":
		return []string{core.RoleStudent, core.RoleGraduate, core.RoleTeacher}, true
	case "exam_schedule":
		return []string{core.RoleStudent, core.RoleGraduate}, true
	case "export_sjtu_exam_calendar", "grades", "grade_details", "gpa", "study_progress":
		return []string{core.RoleStudent}, false
	case "training_plan", "program_plans", "download_plan", "course_equivalences",
		"offerings", "syllabi", "syllabus", "teaching_progress":
		return []string{core.RoleStudent, core.RoleTeacher}, false
	}
	return nil, false
}

// TeachingToolRoles returns the supported saved identities in display order.
func TeachingToolRoles(name string) []string {
	roles, _ := teachingAccess(name)
	return roles
}

func teachingRoute(name, role string, graduate bool) (string, error) {
	roles, override := teachingAccess(name)
	if !slices.Contains(roles, role) {
		switch role {
		case core.RoleTeacher:
			return "", shared.Failure(core.ErrDenied, "该查询仅支持学生个人数据。当前以教师身份连接，查询本人授课课表请使用 sjtu-mcp timetable。")
		case core.RoleGraduate:
			if name == "export_sjtu_exam_calendar" {
				return "", shared.Failure(core.ErrDenied, "研究生考试暂不支持导出日历，请使用 exam_schedule 或 sjtu-mcp exams 查询。")
			}
			return "", shared.Failure(core.ErrDenied, "当前以研究生身份连接，此工具仅接入了本科教学信息服务网。研究生可查本人课表、空档和考试，也可导出课表。")
		}
		return "", core.NewFailure(core.ErrDenied)
	}
	if graduate {
		if !override {
			return "", core.NewFailure(core.ErrDenied)
		}
		if role == core.RoleTeacher {
			return "", shared.Failure(core.ErrDenied, "研究生个人课表仅支持学生身份。教师请去掉 graduate 或 --graduate 查询本人授课课表。")
		}
		return core.RoleGraduate, nil
	}
	return role, nil
}

// Check access inside the same session snapshot used for all requests, including
// calendar exports and makeup dates. Never write a one-off route into the jar.
func withTeaching[T any](ctx context.Context, c *Client, tool string, graduate bool, query func(teachingSession) (T, error)) (T, error) {
	return core.WithTeachingSession(ctx, c.Store, func(jar *core.CookieJar) (T, error) {
		route, err := teachingRoute(tool, jar.Role, graduate)
		if err != nil {
			var zero T
			return zero, err
		}
		return query(teachingSession{ctx: ctx, client: c.HTTPClient(), jar: jar, route: route})
	})
}
