package cli

import (
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
)

func TestCanvasRejectsInvalidFlagsWithoutLeakingSecrets(t *testing.T) {
	checkInvalidFlags(t, [][]string{
		{"canvas", "deadlines", "--export-ics", "--page", "1"},
		{"canvas", "deadlines", "--export-ics", "--days", "91"},
		{"canvas", "deadlines", "--export-ics", "--limit", "1"},
		{"canvas", "deadlines", "--export-ics", "--query="},
		{"canvas", "deadlines", "--export-ics", "--path", "secret-marker"},
		{"canvas", "missing", "--export-ics"},
		{"canvas", "discussions", "--unread"},
		{"canvas", "discussion", "--course", "2"},
		{"canvas", "discussion", "--topic", "3"},
		{"canvas", "discussion", "--course", "0", "--topic", "3"},
		{"canvas", "discussion", "--course", "2", "--topic", "0"},
		{"canvas", "discussion", "--course", "2", "--topic", "3", "--limit", "101"},
		{"canvas", "discussion", "--course", "2", "--topic", "3", "--student", "secret-marker"},
		{"canvas", "messages", "--scope="},
		{"canvas", "messages", "--scope", "secret-marker"},
		{"canvas", "messages", "--conversation", "0"},
		{"canvas", "messages", "--conversation", "5", "--scope", "unread"},
		{"canvas", "messages", "--conversation", "5", "--page", "1"},
		{"canvas", "messages", "--limit", "10"},
		{"canvas", "recent", "--course", "2"},
		{"canvas", "recent", "--days", "0"},
		{"canvas", "recent", "--days", "31"},
		{"canvas", "recent", "--start", "secret-marker"},
		{"canvas", "recent", "--limit", "51"},
		{"canvas", "discussions", "--course", "2", "--student", "secret-marker"},
		{"canvas", "announcements", "--course", "2", "--unread"},
		{"canvas", "folders"},
		{"canvas", "folders", "--course", "2", "--folder", "0"},
		{"canvas", "files", "--course", "2", "--folder", "secret-marker"},
		{"canvas", "download", "--course", "2", "--file", "5"},
		{"canvas", "download", "--course", "2", "--file", "5", "--assignment", "0", "--confirm-save"},
		{"canvas", "download", "--course", "2", "--file", "5", "--assignment", "3"},
		{"canvas", "download", "--course", "2", "--file", "0", "--confirm-save"},
		{"canvas", "download", "--file", "5", "--confirm-save"},
		{"canvas", "download", "--course", "2", "--file", "5", "--confirm-save", "--url", "secret-marker"},
		{"canvas", "download", "--course", "2", "--file", "5", "--confirm-save", "--path", "secret-marker"},
		{"canvas", "pages", "--course", "2", "--folder", "3"},
		{"canvas", "videos"},
		{"canvas", "videos", "--course", "1", "--date", "2026-02-29"},
		{"canvas", "videos", "--course", "1", "--limit", "51"},
		{"canvas", "videos", "--course", "1", "--query", "secret-marker"},
		{"canvas", "subtitles", "--course", "1"},
		{"canvas", "subtitles", "--course", "1", "--recording", "1", "--start-sec", "-1"},
		{"canvas", "subtitles", "--course", "1", "--recording", "1", "--start-sec", "15", "--end-sec", "10"},
		{"canvas", "subtitles", "--course", "1", "--recording", "1", "--end-sec", "secret-marker"},
		{"canvas", "subtitles", "--course", "1", "--recording", "1", "--limit", "101"},
		{"canvas", "video-summary", "--course", "1"},
		{"canvas", "video-summary", "--course", "1", "--recording", "1", "--url", "secret-marker"},
		{"canvas", "modules"},
		{"canvas", "syllabus"},
		{"canvas", "syllabus", "--course", "8", "--query", "secret-marker"},
		{"canvas", "groups", "--course", "0"},
		{"canvas", "groups", "--course", "1", "--student", "secret-marker"},
		{"canvas", "quizzes"},
		{"canvas", "quizzes", "--course", "0"},
		{"canvas", "quizzes", "--course", "1", "--limit", "51"},
		{"canvas", "quizzes", "--course", "1", "--student", "secret-marker"},
		{"canvas", "items", "--course", "8"},
		{"canvas", "pages", "--course", "8", "--module", "9"},
		{"canvas", "page", "--course", "8", "--slug", "https://secret-marker/"},
		{"canvas", "page", "--course", "8", "--slug", "review"},
		{"canvas", "feedback", "--course", "8"},
		{"canvas", "feedback", "--assignment", "1"},
		{"canvas", "feedback", "--course", "8", "--assignment", "0"},
		{"canvas", "feedback", "--course", "8", "--assignment", "1", "--student", "secret-marker"},
		{"canvas", "assignment", "--course", "1"},
		{"canvas", "assignment", "--assignment", "1"},
		{"canvas", "assignment", "--course", "0", "--assignment", "2"},
		{"canvas", "assignment", "--course", "1", "--assignment", "0"},
		{"canvas", "assignment", "--course", "1", "--assignment", "2", "--include", "secret-marker"},
		{"canvas", "summary", "--course", "0"},
		{"canvas", "summary", "--course="},
		{"canvas", "summary", "--days", "7"},
		{"canvas", "summary", "--query", "secret-marker"},
		{"canvas", "summary", "123"},
		{"canvas", "deadlines", "--start", "2026-02-29"},
		{"canvas", "deadlines", "--days", "91"},
		{"canvas", "deadlines", "--submittable"},
		{"canvas", "missing", "--days", "5"},
		{"canvas", "missing", "--course", "0"},
		{"canvas", "assignments"},
		{"canvas", "grades"},
		{"canvas", "grades", "--course", "0"},
		{"canvas", "grades", "--course", "2", "--student", "secret-marker"},
		{"canvas", "grades", "--course", "2", "--limit", "51"},
		{"canvas", "assignments", "--course", "1e2"},
		{"canvas", "todo", "--course", "1"},
		{"canvas", "course-grades"},
		{"canvas", "course-grades", "--course", "0"},
		{"canvas", "course-grades", "--course", "1", "--student", "secret-marker"},
		{"canvas", "video-views", "--course", "1"},
		{"canvas", "video-views", "--recording", "2"},
		{"canvas", "video-views", "--course", "1", "--recording", "0"},
		{"canvas", "export-subtitles", "--course", "1"},
		{"canvas", "export-subtitles", "--course", "1", "--recordings", "0", "--confirm-save"},
		{"canvas", "export-subtitles", "--course", "1", "--recordings", "1,abc", "--confirm-save"},
		{"canvas", "download-course"},
		{"canvas", "download-course", "--course", "0", "--confirm-save"},
		{"canvas", "download-course", "--course", "1", "--confirm-save", "--path", "secret-marker"},
	})
}

func TestCanvasDownloadCLIRequiresLogin(t *testing.T) {
	svc := services.NewClient(&core.Store{HomeDir: t.TempDir()})
	for _, extra := range [][]string{nil, {"--assignment", "6"}} {
		args := append([]string{"canvas", "download", "--course", "8", "--file", "43", "--confirm-save"}, extra...)
		if code, out, stderr := runTestCLI(t, svc, args...); code != 1 || !strings.Contains(out+stderr, "login canvas") {
			t.Fatal(code, out, stderr)
		}
	}
}
