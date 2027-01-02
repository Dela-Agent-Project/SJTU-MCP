package canvas

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
)

func TestRecordingDownloadAndExport(t *testing.T) {
	ctx := t.Context()
	c := videoFixture(t, func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "course_vod_urls_new") {
			return servicetest.JSON(200, `{"data":{"courseVodViewList":[{"url":"https://videos.sjtu.edu.cn/a.mp4?private=1","viewNum":1,"vodTime":610}]}}`), nil
		}
		return servicetest.JSON(200, `{"data":{"afterAssemblyList":[{"bg":0,"ed":1500,"res":"第一段"},{"bg":2000,"ed":3000,"res":"第二段"}]}}`), nil
	})
	base := c.HTTP.Transport
	c.HTTP.Transport = servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "videos.sjtu.edu.cn" {
			return base.RoundTrip(r)
		}
		if r.Header.Get("jwt-token") != "" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Fatal("credential forwarded")
		}
		r2 := servicetest.JSON(200, "video")
		r2.ContentLength = 5
		r2.Header.Set("Content-Type", "video/mp4")
		return r2, nil
	})
	q := CanvasVideoQuery{Course: 93095, Recording: 312939}
	views, text, e := c.Views(ctx, q)
	if e != nil || len(views.Items) != 1 || strings.Contains(text, "private") {
		t.Fatal("unexpected views", e)
	}
	saved, _, e := c.DownloadVideo(ctx, VideoDownload{q, 1, true})
	if e != nil || saved.Bytes != 5 {
		t.Fatal("download", e)
	}
	batch, _, e := c.ExportSubtitles(ctx, ExportQuery{93095, []int{312939, 312939, 3}, true})
	if e != nil || len(batch.Files) != 1 || len(batch.Failed) != 1 {
		t.Fatal("export", e)
	}
	b, e := os.ReadFile(batch.Files[0])
	if e != nil || !strings.Contains(string(b), "[00:02-00:03] 第二段") {
		t.Fatal("missing end of transcript")
	}
}

func TestCourseFilesAndPrivateIndex(t *testing.T) {
	ctx := t.Context()
	c := videoClient(t, func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/api/v1/courses/1":
			return servicetest.JSON(200, `{"id":1,"name":"光学"}`), nil
		case "/api/v1/courses/1/folders":
			return servicetest.JSON(200, `[{"id":1,"full_name":"slides/../week1"}]`), nil
		case "/api/v1/courses/1/files":
			return servicetest.JSON(200, `[{"id":7,"folder_id":1,"display_name":"导论.pdf","size":3,"updated_at":"now","hidden_for_user":false,"locked_for_user":false,"url":"/files/7/download?verifier=hidden"}]`), nil
		case "/api/v1/courses/1/pages":
			return servicetest.JSON(404, "{}"), nil
		case "/files/7/download":
			return videoRedirect(servicetest.StorageURL), nil
		case "/course/file":
			if r.Header.Get("Authorization") != "" {
				t.Fatal("leaked credential")
			}
			return servicetest.JSON(200, "pdf"), nil
		default:
			return servicetest.JSON(200, "[]"), nil
		}
	})
	q := SaveCourse{1, true}
	result, _, err := c.DownloadCourse(ctx, q)
	if err != nil || len(result.Files) != 1 || !strings.Contains(result.Files[0], filepath.Join("slides", "folder", "week1")) {
		t.Fatal(result, err)
	}
	again, _, err := c.DownloadCourse(ctx, q)
	if err != nil || len(again.Skipped) != 1 {
		t.Fatal("unchanged file downloaded twice", err)
	}
	indexed, _, e := c.IndexCourse(ctx, q)
	if e != nil || indexed.Count != 1 || len(indexed.Unavailable) != 1 {
		t.Fatal("index", e)
	}
	found, text, e := c.Search(ctx, Search{Query: "导论"})
	if e != nil || len(found.Items) != 1 || strings.Contains(text, "verifier") {
		t.Fatal("search", e)
	}
	if e := c.Store.SaveToken(ctx, core.ServiceCanvas, "another-login"); e != nil {
		t.Fatal(e)
	}
	found, _, e = c.Search(ctx, Search{Query: "导论"})
	if e != nil || len(found.Items) != 0 {
		t.Fatal("cross-login cache")
	}
}

func TestCanvasActionConfirmation(t *testing.T) {
	t.Setenv("SJTU_MCP_CONFIRM_MODE", "code")
	ctx := t.Context()
	writes := 0
	c := videoClient(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/api/v1/users/self/profile" {
			return servicetest.JSON(200, `{"id":1}`), nil
		}
		if r.URL.Path == "/api/v1/courses/1/assignments/2" {
			return servicetest.JSON(200, `{"id":2,"name":"exercise"}`), nil
		}
		if r.Method != "POST" || r.URL.Path != "/api/v1/courses/1/assignments/2/submissions" || r.FormValue("submission[body]") != "one" {
			t.Fatal("wrong target or body")
		}
		writes++
		return servicetest.JSON(201, `{"id":3}`), nil
	})
	q := Action{Action: "submit", Course: 1, Assignment: 2, Body: "one"}
	if _, _, e := c.Write(ctx, q); !core.IsFailureCode(e, core.ErrTerminal) || writes != 0 {
		t.Fatal(e)
	}
}
