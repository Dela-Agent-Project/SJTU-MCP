package cli

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
)

func TestTransferCLI(t *testing.T) {
	t.Setenv("SJTU_MCP_CONFIRM_MODE", "code")
	c := services.NewClient(&core.Store{HomeDir: t.TempDir(), Keyring: servicetest.NewKeyring()})
	for _, service := range []core.Service{core.ServiceCanvas, core.ServiceJCourse, core.ServicePan} {
		if e := c.Store.SaveToken(t.Context(), service, "fixture"); e != nil {
			t.Fatal(e)
		}
	}
	c.HTTP.Transport = servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" && r.URL.Path != "/user/v1/space/1/personal" {
			t.Fatal("unexpected remote mutation", r.Method)
		}
		switch r.URL.Path {
		case "/api/v1/users/self/profile", "/api/auth/me":
			return servicetest.JSON(200, `{"id":2,"username":"test"}`), nil
		case "/api/v1/courses/7":
			return servicetest.JSON(200, `{"id":7,"name":"lesson"}`), nil
		case "/api/v1/courses/7/files", "/api/v1/courses/7/folders", "/api/v1/courses/7/assignments", "/api/v1/courses/7/discussion_topics", "/api/v1/courses/7/pages", "/api/v1/users/self/todo", "/api/announcement/":
			return servicetest.JSON(200, "[]"), nil
		case "/api/v1/conversations/5":
			if r.URL.Query().Get("auto_mark_as_read") != "false" {
				t.Fatal("implicit mark read")
			}
			return servicetest.JSON(200, `{"id":5,"messages":[{"id":1,"body":"hi"}]}`), nil
		case "/api/v1/courses/7/discussion_topics/1":
			return servicetest.JSON(200, `{"id":1,"title":"Intro"}`), nil
		case "/api/v1/courses/7/discussion_topics/1/view":
			return servicetest.JSON(200, `{"view":[{"id":1,"replies":[{"id":2,"message":"<b>nested</b>"}]}]}`), nil
		case "/api/v1/courses/7/enrollments":
			return servicetest.JSON(200, `[{"grades":{"current_score":85}}]`), nil
		case "/api/teacher/1":
			return servicetest.JSON(200, `{"id":1,"name":"teacher"}`), nil
		case "/user/v1/space/1/personal":
			return servicetest.JSON(200, `{"accessToken":"temporary","libraryId":"lib","spaceId":"space"}`), nil
		case "/api/v1/directory/lib/space":
			return servicetest.JSON(200, `{"contents":[{"name":"note","type":"file","size":"4"}]}`), nil
		case "/api/v1/directory/lib/space/note":
			return servicetest.JSON(200, `{"name":"note","type":"file"}`), nil
		case "/api/v1/file/lib/space/note":
			resp := servicetest.JSON(200, "test")
			resp.ContentLength = 4
			return resp, nil
		}
		t.Fatal("unexpected request", r.URL.Path)
		return nil, nil
	})
	for args, want := range map[string]string{
		"canvas messages --conversation 5": "hi", "canvas discussion --course 7 --topic 1": "nested",
		"canvas todo": "items", "canvas total --course 7": "85", "canvas download-course --course 7 --confirm-save": "files",
		"canvas index --course 7 --confirm-save": "count", "canvas search --query intro": "items",
		"pan list": "note", "pan info --path note": "file", "pan download --path note --confirm-save": "bytes",
		"jcourse teacher --teacher 1": "teacher", "jcourse announcements": "items",
	} {
		code, out, msg := runTestCLI(t, c, append(strings.Fields(args), "--json")...)
		if code != 0 || !strings.Contains(out, want) || strings.Contains(out, "temporary") {
			t.Fatal(args, out, msg)
		}
	}
	f := filepath.Join(t.TempDir(), "test.txt")
	if e := os.WriteFile(f, []byte("draft"), 0600); e != nil {
		t.Fatal(e)
	}
	for _, args := range [][]string{{"pan", "upload", "--local-path", f, "--path", "file"}, {"pan", "mkdir", "--path", "new"}} {
		if code, _, msg := runTestCLI(t, c, args...); code == 0 || !strings.Contains(msg, "confirm pan-") {
			t.Fatal(args, msg)
		}
	}
	for service, payload := range map[string]string{"canvas": `{"action":"message","body":"private","recipients":[2]}`, "jcourse": `{"action":"vote","review":3,"vote":0}`} {
		var result bytes.Buffer
		code := Run(t.Context(), c, []string{service, "write", "--stdin"}, &IO{Stdin: strings.NewReader(payload), Stdout: &result, Stderr: &result})
		if code == 0 || !strings.Contains(result.String(), "confirm "+service+"-") || strings.Contains(result.String(), "private") {
			t.Fatal(service, result.String())
		}
	}
}
