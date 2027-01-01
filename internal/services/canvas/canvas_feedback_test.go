package canvas

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
)

func TestCanvasAssignmentFeedback(t *testing.T) {
	const submission = `{
        "assignment_id":1001,"user_id":42,"workflow_state":"graded","attempt":2,
        "submitted_at":"2026-12-28T22:00:00Z","graded_at":"2026-12-29T08:00:00Z",
        "posted_at":"2026-12-29T08:00:00Z","score":0,"grade":"F","grade_matches_current_submission":false,
        "body":"secret-answer","grader_id":99999,"preview_url":"https://oc.sjtu.edu.cn/secret-preview",
        "attachments":[{"display_name":"hw7.pdf","size":2048,"url":"https://s3.jcloud.sjtu.edu.cn/secret-s3"}],
        "submission_comments":[
            {"author_id":88888,"author_name":"助教王老师","comment":"边界条件未写齐。<a href=\"https://oc.sjtu.edu.cn/?token=secret-link\">说明</a>","created_at":"2026-12-29T08:05:00Z"},
            {"hidden":true,"comment":"secret-hidden"},{"draft":true,"comment":"secret-draft"}
        ]
    }`
	payload := submission
	calls := 0
	c := canvasFixture(t, func(r *http.Request) (*http.Response, error) {
		calls++
		switch r.URL.RequestURI() {
		case "/api/v1/users/self/profile":
			return servicetest.JSON(200, `{"id":42}`), nil
		case "/api/v1/courses/93095/assignments/1001/submissions/self?include%5B%5D=submission_comments":
			return servicetest.JSON(200, payload), nil
		default:
			t.Fatal(r.URL)
			return nil, nil
		}
	})
	for _, bad := range []CanvasAssignmentQuery{{Assignment: 1}, {Course: 8}, {Course: -1, Assignment: 1}} {
		if _, _, err := c.GetCanvasAssignmentFeedback(t.Context(), bad); !core.IsFailureCode(err, core.ErrUsage) || calls != 0 {
			t.Fatal(err, calls)
		}
	}
	q := CanvasAssignmentQuery{Course: 93095, Assignment: 1001}
	got, text, err := c.GetCanvasAssignmentFeedback(t.Context(), q)
	if err != nil || calls != 2 || got.Status != "已批改" || got.SubmittedAt != "2026-12-29T06:00:00+08:00" || got.Score == nil || *got.Score != 0 || got.Grade != "F" || len(got.Comments) != 1 || len(got.Attachments) != 1 {
		t.Fatal(got, err)
	}
	for _, want := range []string{"助教王老师", "边界条件未写齐", "hw7.pdf", "之前的提交", "得分 0"} {
		if !strings.Contains(text, want) {
			t.Fatal(text)
		}
	}
	raw, _ := json.Marshal(got)
	for _, secret := range []string{"secret-", "99999", "88888"} {
		if strings.Contains(text+string(raw), secret) {
			t.Fatal(text, string(raw))
		}
	}
	for _, hidden := range []string{
		strings.Replace(submission, `"posted_at":"2026-12-29T08:00:00Z"`, `"posted_at":null`, 1),
		strings.Replace(submission, `"posted_at":"2026-12-29T08:00:00Z"`, `"posted_at":"2027-02-02T08:00:00Z"`, 1),
		strings.Replace(submission, `"score":0`, `"excused":true,"score":0`, 1),
	} {
		payload = strings.Replace(hidden, `"score":0,"grade":"F"`, `"score":77.5,"grade":"secret-grade"`, 1)
		got, text, err := c.GetCanvasAssignmentFeedback(t.Context(), q)
		if err != nil || got.Score != nil || got.Grade != "" || got.GradedAt != "" || got.MatchesCurrentSubmission != nil || strings.Contains(text, "77.5") || strings.Contains(text, "secret-grade") {
			t.Fatal(got, text, err)
		}
	}
	for _, bad := range []string{`"user_id":42`, `"assignment_id":1001`, `"attempt":2`, `"size":2048`} {
		payload = strings.Replace(submission, bad, strings.Split(bad, ":")[0]+":-1", 1)
		if got, text, err := c.GetCanvasAssignmentFeedback(t.Context(), q); !core.IsFailureCode(err, core.ErrResponse) || got != nil || text != "" {
			t.Fatal(got, text, err)
		}
	}
}
