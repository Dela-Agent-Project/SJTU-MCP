package jcourse

import (
	"testing"
)

func TestCommunityChanges(t *testing.T) {
	zero := 0
	for _, tc := range []struct {
		q            Change
		method, path string
	}{
		{Change{Action: "set_notification", Course: 3, Level: &zero}, "POST", "course/3/notification"},
		{Change{Action: "vote", Review: 4, Vote: &zero}, "POST", "review/4/vote"},
		{Change{Action: "create_review", Course: 3, Content: "评价", Rating: 4}, "POST", "review/"},
		{Change{Action: "update_review", Review: 4, Content: "修改", Rating: 3}, "PUT", "review/4"},
		{Change{Action: "delete_review", Review: 4}, "DELETE", "review/4"},
		{Change{Action: "add_enrollment", Course: 5, Semester: "2026-2027-1"}, "POST", "course/5/enrollment"},
		{Change{Action: "delete_enrollment", Enrollment: 6}, "DELETE", "course/enrollment/6"},
	} {
		method, path, _, e := tc.q.request()
		if e != nil || method != tc.method || path != tc.path {
			t.Error(tc.q.Action, method, path, e)
		}
	}
	for _, q := range []Change{{Action: "vote", Review: 4}, {Action: "set_notification", Course: 3}, {Action: "delete_enrollment", Course: 5}} {
		if _, _, _, e := q.request(); e == nil {
			t.Error("missing required field", q.Action)
		}
	}
}
