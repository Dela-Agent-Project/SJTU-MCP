package canvas

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
)

func studyClient(t *testing.T, handler servicetest.Transport) *Client {
	t.Helper()
	store := &core.Store{HomeDir: t.TempDir(), Keyring: servicetest.NewKeyring()}
	if err := store.SaveToken(t.Context(), core.ServiceCanvas, "canvas-token-secret"); err != nil {
		t.Fatal(err)
	}
	httpClient := core.NewManualHTTPClient()
	httpClient.Transport = handler
	return &Client{Session: account.Session{Store: store, HTTP: httpClient}}
}

func TestListCanvasTodo(t *testing.T) {
	c := studyClient(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/api/v1/users/self/todo" || r.Header.Get("Authorization") != "Bearer canvas-token-secret" {
			t.Fatalf("unexpected request: %s", r.URL)
		}
		return servicetest.JSON(200, `[
			{"type":"submitting","course_id":101,"context_name":"高等数学","title":"提交第 1 次作业","assignment":{"id":55,"name":"第 1 次作业","due_at":"2026-12-30T15:59:00Z"}},
			{"type":"grading","course_id":102,"context_name":"大学物理","title":"查看互评"}
		]`), nil
	})
	out, text, err := c.ListCanvasTodo(t.Context(), struct{}{})
	if err != nil || len(out.Items) != 2 {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	if out.Items[0].DueAt != "2026-12-30T23:59:00+08:00" || out.Items[0].AssignmentID != 55 || out.Items[0].CourseName != "高等数学" {
		t.Fatalf("unexpected item: %+v", out.Items[0])
	}
	if !strings.Contains(text, "第 1 次作业") || !strings.Contains(text, "2026/12/30 23:59") || !strings.Contains(text, "查看互评") {
		t.Fatalf("unexpected text: %s", text)
	}

	empty := studyClient(t, func(r *http.Request) (*http.Response, error) {
		return servicetest.JSON(200, `[]`), nil
	})
	outEmpty, textEmpty, err := empty.ListCanvasTodo(t.Context(), struct{}{})
	if err != nil || len(outEmpty.Items) != 0 || !strings.Contains(textEmpty, "没有") {
		t.Fatalf("empty out=%+v text=%q err=%v", outEmpty, textEmpty, err)
	}
}

func TestGetCanvasCourseGrades(t *testing.T) {
	c := studyClient(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/api/v1/courses/88/enrollments" || r.URL.Query().Get("user_id") != "self" {
			t.Fatalf("unexpected request: %s", r.URL)
		}
		return servicetest.JSON(200, `[
			{"type":"TeacherEnrollment","grades":{"current_score":100,"final_score":100}},
			{"type":"StudentEnrollment","grades":{"current_score":92.5,"final_score":0,"current_grade":"A-","final_grade":"F","unposted_current_score":99.9,"unposted_final_score":99.9,"unposted_current_grade":"secret-grade","unposted_final_grade":"secret-final"}}
		]`), nil
	})
	if _, _, err := c.GetCanvasCourseGrades(t.Context(), CanvasCourseGradesQuery{Course: 0}); !core.IsFailureCode(err, core.ErrUsage) {
		t.Fatalf("expected ErrUsage, got %v", err)
	}
	out, text, err := c.GetCanvasCourseGrades(t.Context(), CanvasCourseGradesQuery{Course: 88})
	if err != nil || out == nil {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	if out.CurrentScore == nil || *out.CurrentScore != 92.5 || out.FinalScore == nil || *out.FinalScore != 0 || out.CurrentGrade != "A-" || out.FinalGrade != "F" {
		t.Fatalf("unexpected grades: %+v", out)
	}
	raw, _ := json.Marshal(out)
	combined := string(raw) + text
	if strings.Contains(combined, "99.9") || strings.Contains(combined, "secret-") || strings.Contains(combined, "unposted") {
		t.Fatalf("leaked unposted grades: %s", combined)
	}
	if !strings.Contains(text, "教务网为准") || !strings.Contains(text, "0 / F") {
		t.Fatalf("unexpected text: %s", text)
	}

	none := studyClient(t, func(r *http.Request) (*http.Response, error) {
		return servicetest.JSON(200, `[]`), nil
	})
	if _, _, err := none.GetCanvasCourseGrades(t.Context(), CanvasCourseGradesQuery{Course: 88}); !core.IsFailureCode(err, core.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestListCanvasVideoViews(t *testing.T) {
	c := videoFixture(t, func(r *http.Request) (*http.Response, error) {
		if strings.TrimPrefix(r.URL.Path, vodRoute) != "v1/course_vod_urls_new" || r.URL.Query().Get("courseId") != "312939" {
			t.Fatalf("unexpected vod request: %s", r.URL)
		}
		return servicetest.JSON(200, `{"status":200,"ok":true,"data":{"courseVodViewList":[
			{"viewNum":1,"vodTime":610,"url":"https://live.sjtu.edu.cn:443/vod/signed.mp4?sign=secret-sig"},
			{"viewNum":2,"vodTime":3665,"url":"https://videos.sjtu.edu.cn/vod/cam2.mp4?token=secret-tok"}
		]}}`), nil
	})
	out, text, err := c.ListCanvasVideoViews(t.Context(), CanvasVideoQuery{Course: 93095, Recording: 312939})
	if err != nil || len(out.Items) != 2 || out.Items[0].View != 1 || *out.Items[0].DurationSec != 610 {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	raw, _ := json.Marshal(out)
	if strings.Contains(string(raw)+text, "secret") || strings.Contains(string(raw)+text, ".mp4") {
		t.Fatalf("signed URL leaked: %s %s", raw, text)
	}
	if !strings.Contains(text, "机位 1  时长 10:10") || !strings.Contains(text, "机位 2  时长 01:01:05") {
		t.Fatalf("unexpected text: %s", text)
	}

	// Reject untrusted URLs or non-mp4 streams.
	for _, bad := range []string{
		`{"courseVodViewList":[{"viewNum":1,"url":"https://evil.example/a.mp4"}]}`,
		`{"courseVodViewList":[{"viewNum":1,"url":"http://live.sjtu.edu.cn/a.mp4"}]}`,
		`{"courseVodViewList":[{"viewNum":1,"url":"https://user@live.sjtu.edu.cn/a.mp4"}]}`,
		`{"courseVodViewList":[{"viewNum":1,"url":"https://live.sjtu.edu.cn/a.m3u8"}]}`,
		`{"courseVodViewList":[{"viewNum":1,"url":"https://live.sjtu.edu.cn:8443/a.mp4"}]}`,
		`{"courseVodViewList":[{"viewNum":0,"url":"https://live.sjtu.edu.cn/a.mp4"}]}`,
	} {
		bc := videoFixture(t, func(r *http.Request) (*http.Response, error) {
			return servicetest.JSON(200, `{"status":200,"ok":true,"data":`+bad+`}`), nil
		})
		if out, _, err := bc.ListCanvasVideoViews(t.Context(), CanvasVideoQuery{Course: 93095, Recording: 312939}); out != nil || !core.IsFailureCode(err, core.ErrResponse) {
			t.Fatalf("expected ErrResponse for %s, got %+v %v", bad, out, err)
		}
	}
}

func TestExportCanvasSubtitles(t *testing.T) {
	c := videoFixture(t, func(r *http.Request) (*http.Response, error) {
		switch strings.TrimPrefix(r.URL.Path, vodRoute) {
		case "v1/course/ai/translate/312939":
			return servicetest.JSON(200, `{"status":200,"ok":true,"dataOk":true,"data":{"afterAssemblyList":[{"bg":0,"ed":5000,"res":"第一段内容"},{"bg":6000,"ed":12000,"res":"第二段内容"}]}}`), nil
		case "v1/course/ai/translate/306683":
			return servicetest.JSON(200, `{"status":200,"ok":true,"dataOk":false,"code":null,"data":null}`), nil
		default:
			t.Fatalf("unexpected vod path: %s", r.URL)
			return nil, nil
		}
	})
	if _, _, err := c.ExportCanvasSubtitles(t.Context(), CanvasSubtitleExportQuery{Course: 93095, Recordings: []int{312939}, ConfirmSave: false}); !core.IsFailureCode(err, core.ErrUsage) || !strings.Contains(err.Error(), "明文") {
		t.Fatalf("expected confirmation prompt, got %v", err)
	}
	over := make([]int, 51)
	for i := range over {
		over[i] = i + 1
	}
	if _, _, err := c.ExportCanvasSubtitles(t.Context(), CanvasSubtitleExportQuery{Course: 93095, Recordings: over, ConfirmSave: true}); !core.IsFailureCode(err, core.ErrUsage) {
		t.Fatalf("expected ErrUsage for >50 recordings, got %v", err)
	}

	res, text, err := c.ExportCanvasSubtitles(t.Context(), CanvasSubtitleExportQuery{Course: 93095, Recordings: []int{312939, 312939, 306683, 999999}, ConfirmSave: true})
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if len(res.Files) != 1 || len(res.Skipped) != 1 || res.Skipped[0] != 306683 || len(res.Failed) != 1 || res.Failed[0] != 999999 {
		t.Fatalf("unexpected batch result: %+v", res)
	}
	content, err := os.ReadFile(res.Files[0])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), "数理方法") || !strings.Contains(string(content), "[00:00-00:05] 第一段内容") || !strings.Contains(string(content), "[00:06-00:12] 第二段内容") {
		t.Fatalf("unexpected subtitle file: %s", string(content))
	}
	if !strings.Contains(text, "已保存 1 个") || !strings.Contains(text, "306683") || !strings.Contains(text, "999999") {
		t.Fatalf("unexpected text: %s", text)
	}

	// Rate limit aborts the batch.
	rl := videoFixture(t, func(r *http.Request) (*http.Response, error) {
		return servicetest.JSON(429, `{}`), nil
	})
	if _, _, err := rl.ExportCanvasSubtitles(t.Context(), CanvasSubtitleExportQuery{Course: 93095, Recordings: []int{312939, 306683}, ConfirmSave: true}); !core.IsFailureCode(err, core.ErrRateLimit) {
		t.Fatalf("expected ErrRateLimit, got %v", err)
	}
}

func TestDownloadCanvasCourse(t *testing.T) {
	calls := 0
	s3Body := "hello-pdf-data"
	c := studyClient(t, func(r *http.Request) (*http.Response, error) {
		calls++
		switch r.URL.String() {
		case canvasOrigin + "/api/v1/courses/8/folders?per_page=50":
			if r.Header.Get("Authorization") != "Bearer canvas-token-secret" {
				t.Fatal("missing auth on folders")
			}
			return servicetest.JSON(200, `[
				{"id":10,"full_name":"course files/Week 1"},
				{"id":11,"full_name":"course files/../../escape"}
			]`), nil
		case canvasOrigin + "/api/v1/courses/8/files?per_page=50":
			if r.Header.Get("Authorization") != "Bearer canvas-token-secret" {
				t.Fatal("missing auth on files")
			}
			return servicetest.JSON(200, `[
				{"id":1,"folder_id":10,"display_name":"lecture.pdf","url":"/files/1/download?download_frd=1&verifier=v1","updated_at":"2026-12-01T00:00:00Z","size":14,"locked_for_user":false,"hidden_for_user":false},
				{"id":2,"folder_id":10,"display_name":"helper.exe","url":"/files/2/download?download_frd=1&verifier=v2","updated_at":"2026-12-01T00:00:00Z","size":14,"locked_for_user":false,"hidden_for_user":false},
				{"id":3,"folder_id":10,"display_name":"hidden.pdf","url":"/files/3/download","size":10,"locked_for_user":false,"hidden_for_user":true},
				{"id":4,"folder_id":10,"display_name":"locked.pdf","url":"/files/4/download","size":10,"locked_for_user":true,"hidden_for_user":false},
				{"id":5,"folder_id":10,"display_name":"huge.zip","url":"/files/5/download","size":1073741825,"locked_for_user":false,"hidden_for_user":false},
				{"id":6,"folder_id":11,"display_name":"badpath.pdf","url":"/files/6/download","size":14,"locked_for_user":false,"hidden_for_user":false}
			]`), nil
		case canvasOrigin + "/files/1/download?download_frd=1&verifier=v1", canvasOrigin + "/files/2/download?download_frd=1&verifier=v2":
			if r.Header.Get("Authorization") != "Bearer canvas-token-secret" {
				t.Fatal("missing auth on download redirect")
			}
			resp := servicetest.JSON(302, "")
			resp.Header.Set("Location", servicetest.StorageURL)
			return resp, nil
		case servicetest.StorageURL:
			if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.Referer() != "" {
				t.Fatalf("leaked credentials to storage: %v", r.Header)
			}
			resp := servicetest.JSON(200, s3Body)
			resp.ContentLength = int64(len(s3Body))
			return resp, nil
		default:
			t.Fatalf("unexpected request: %s", r.URL)
			return nil, nil
		}
	})

	if _, _, err := c.DownloadCanvasCourse(t.Context(), CanvasCourseDownloadQuery{Course: 8, ConfirmSave: false}); !core.IsFailureCode(err, core.ErrUsage) || !strings.Contains(err.Error(), "明文") {
		t.Fatalf("expected confirmation prompt, got %v", err)
	}
	if calls != 0 {
		t.Fatalf("network called without confirmSave: %d", calls)
	}

	res, text, err := c.DownloadCanvasCourse(t.Context(), CanvasCourseDownloadQuery{Course: 8, ConfirmSave: true})
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if len(res.Files) != 2 || len(res.Skipped) != 2 || len(res.Failed) != 2 {
		t.Fatalf("unexpected result: %+v", res)
	}
	if !strings.HasSuffix(res.Files[0], "-lecture.pdf") || !strings.HasSuffix(res.Files[1], "-helper.exe.download") {
		t.Fatalf("unexpected saved paths: %+v", res.Files)
	}
	for _, p := range res.Files {
		dir, _ := c.Store.DownloadDir()
		if !withinDir(dir, p) || !strings.Contains(p, filepath.Join("course-8", "course files", "Week 1")) {
			t.Fatalf("unexpected folder layout: %s", p)
		}
	}
	if !strings.Contains(text, "已保存 2 个") || !strings.Contains(text, "跳过 2 个") || !strings.Contains(text, "失败 2 个") {
		t.Fatalf("unexpected text: %s", text)
	}

	// Second run skips already-downloaded files with matching updated_at and size.
	calls = 0
	res2, _, err := c.DownloadCanvasCourse(t.Context(), CanvasCourseDownloadQuery{Course: 8, ConfirmSave: true})
	if err != nil {
		t.Fatalf("second run err=%v", err)
	}
	if len(res2.Files) != 0 || len(res2.Skipped) != 4 || len(res2.Failed) != 2 || calls != 2 {
		t.Fatalf("second run did not dedup: %+v calls=%d", res2, calls)
	}
}
