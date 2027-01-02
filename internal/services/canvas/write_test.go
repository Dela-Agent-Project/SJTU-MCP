package canvas

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
)

func TestCanvasWriteTargets(t *testing.T) {
	for _, tc := range []struct {
		q            Action
		method, path string
	}{
		{Action{Action: "submit", Course: 1, Assignment: 2, Body: "text"}, "POST", "courses/1/assignments/2/submissions"},
		{Action{Action: "submit", Course: 1, Assignment: 2, URL: "https://example.org"}, "POST", "courses/1/assignments/2/submissions"},
		{Action{Action: "comment", Course: 1, Assignment: 2, Comment: "abc"}, "PUT", "courses/1/assignments/2/submissions/self"},
		{Action{Action: "post", Course: 1, Title: "abc", Body: "body", Announcement: true}, "POST", "courses/1/discussion_topics"},
		{Action{Action: "reply", Course: 1, Topic: 2, Entry: 3, Body: "body"}, "POST", "courses/1/discussion_topics/2/entries/3/replies"},
		{Action{Action: "message", Conversation: 1, Body: "body"}, "POST", "conversations/1/add_message"},
		{Action{Action: "mark_read", Conversation: 1}, "PUT", "conversations/1"},
		{Action{Action: "mark_read", Course: 1, Topic: 2}, "PUT", "courses/1/discussion_topics/2/read"},
		{Action{Action: "calendar_create", Context: "user_1", Start: "2026-10-01T12:00:00+08:00", Title: "event"}, "POST", "calendar_events"},
		{Action{Action: "calendar_delete", Event: 2}, "DELETE", "calendar_events/2"},
	} {
		method, path, _, e := tc.q.request()
		if e != nil || method != tc.method || path != tc.path {
			t.Error(tc.q.Action, method, path, e)
		}
	}
	q := Action{Action: "submit", Course: 1, Assignment: 2, Body: "text", Files: []string{"also-file"}}
	if _, _, _, e := q.request(); e == nil {
		t.Fatal("ambiguous submission accepted")
	}
}

func TestSubmissionUploadHostSeparation(t *testing.T) {
	dest := "https://oc.sjtu.edu.cn/api/v1/files/88"
	c := videoClient(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "s3.jcloud.sjtu.edu.cn" {
			if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
				t.Fatal("token reached storage")
			}
			if r.FormValue("key") != "object" {
				t.Fatal("missing upload field")
			}
			return videoRedirect(dest), nil
		}
		if r.URL.Host != "oc.sjtu.edu.cn" || r.Header.Get("Authorization") != "Bearer canvas-secret" {
			t.Fatal("unexpected destination")
		}
		if r.Method == "POST" {
			return servicetest.JSON(200, `{"upload_url":"https://s3.jcloud.sjtu.edu.cn/","upload_params":{"key":"object"}}`), nil
		}
		return servicetest.JSON(200, `{"id":88}`), nil
	})
	path := filepath.Join(t.TempDir(), "paper.txt")
	if e := os.WriteFile(path, []byte("draft"), 0600); e != nil {
		t.Fatal(e)
	}
	f, e := account.OpenUpload(path, 100)
	if e != nil {
		t.Fatal(e)
	}
	defer f.File.Close()
	send := func() (int, error) {
		return c.upload(t.Context(), "canvas-secret", "courses/1/assignments/2/submissions", f)
	}
	if id, e := send(); e != nil || id != 88 {
		t.Fatal(id, e)
	}
	dest = "https://example.org/api/v1/files/88"
	if _, e = send(); e == nil {
		t.Fatal("accepted off-site confirmation")
	}
}
