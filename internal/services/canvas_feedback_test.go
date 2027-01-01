package services

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

func TestCanvasAssignmentFeedback(t *testing.T) {
	ctx := t.Context()
	c := NewClient(&core.Store{HomeDir: t.TempDir(), Keyring: newFakeRing()})
	c.Now = func() time.Time { return time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC) }
	if err := c.Store.SaveToken(ctx, core.ServiceCanvas, "canvas-token"); err != nil {
		t.Fatal(err)
	}
	c.HTTP = &http.Client{Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/api/v1/users/self/profile":
			return jsonResp(200, `{"id":42}`), nil
		case "/api/v1/courses/93095/assignments/1001/submissions/self":
			if r.URL.Query().Get("include[]") != "submission_comments" {
				t.Fatalf("missing submission_comments include: %s", r.URL.RawQuery)
			}
			return jsonResp(200, `{
				"assignment_id": 1001,
				"user_id": 42,
				"workflow_state": "graded",
				"attempt": 2,
				"submitted_at": "2026-12-28T10:00:00Z",
				"graded_at": "2026-12-29T08:00:00Z",
				"posted_at": "2026-12-29T08:00:00Z",
				"score": 95,
				"grade": "95",
				"grade_matches_current_submission": true,
				"grader_id": 99999,
				"preview_url": "https://oc.sjtu.edu.cn/secret-preview",
				"attachments": [{"display_name": "hw7.pdf", "size": 2048, "url": "https://s3.jcloud.sjtu.edu.cn/secret-s3"}],
				"submission_comments": [
					{"author_id": 88888, "author_name": "助教王老师", "comment": "第三题推导非常清晰，扣 5 分因边界条件未写齐。", "created_at": "2026-12-29T08:05:00Z"}
				]
			}`), nil
		case "/api/v1/courses/93095/assignments/1002/submissions/self":
			// Unposted grade must not be leaked.
			return jsonResp(200, `{
				"assignment_id": 1002,
				"user_id": 42,
				"workflow_state": "submitted",
				"score": 77,
				"grade": "77",
				"posted_at": null,
				"submission_comments": []
			}`), nil
		default:
			t.Fatalf("unexpected route: %s", r.URL.Path)
			return nil, nil
		}
	})}

	got, text, err := c.GetCanvasAssignmentFeedback(ctx, CanvasFeedbackQuery{Course: 93095, Assignment: 1001})
	if err != nil || got.Status != "已批改" || got.Score == nil || *got.Score != 95 || len(got.Comments) != 1 || len(got.Attachments) != 1 {
		t.Fatalf("feedback: %+v err=%v", got, err)
	}
	if !strings.Contains(text, "助教王老师") || !strings.Contains(text, "边界条件未写齐") || !strings.Contains(text, "hw7.pdf") {
		t.Fatalf("unexpected text: %s", text)
	}
	raw, _ := json.Marshal(got)
	for _, secret := range []string{"secret-s3", "secret-preview", "99999", "88888"} {
		if strings.Contains(string(raw)+text, secret) {
			t.Fatalf("unexpected secret disclosure: %s", secret)
		}
	}

	unposted, unpostedText, err := c.GetCanvasAssignmentFeedback(ctx, CanvasFeedbackQuery{Course: 93095, Assignment: 1002})
	if err != nil || unposted.Score != nil || unposted.Grade != "" || strings.Contains(unpostedText, "77") {
		t.Fatalf("unposted score must stay hidden: %+v %s err=%v", unposted, unpostedText, err)
	}

	if _, _, err := c.GetCanvasAssignmentFeedback(ctx, CanvasFeedbackQuery{Course: 0, Assignment: 1}); !core.IsFailureCode(err, core.ErrUsage) {
		t.Fatalf("expected ErrUsage, got %v", err)
	}
}
