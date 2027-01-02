package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
)

func TestPanCLICommands(t *testing.T) {
	store := &core.Store{HomeDir: t.TempDir(), Keyring: servicetest.NewKeyring()}
	if err := store.SaveToken(t.Context(), core.ServicePan, "utok-1"); err != nil {
		t.Fatal(err)
	}
	svc := services.NewClient(store)
	var lastStrategy string
	svc.HTTP.Transport = servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/user/v1/space/1/personal":
			return servicetest.JSON(http.StatusOK, `{"libraryId":"lib1","spaceId":"sp1","accessToken":"atk1"}`), nil
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/directory/lib1/sp1/docs":
			if r.URL.Query().Has("info") {
				return servicetest.JSON(http.StatusOK, `{"name":"docs","type":"dir"}`), nil
			}
			return servicetest.JSON(http.StatusOK, `{"contents":[{"name":"a.pdf","type":"file","size":10}],"totalNum":1}`), nil
		case r.Method == http.MethodPut && r.URL.Path == "/api/v1/directory/lib1/sp1/docs/new":
			return servicetest.JSON(http.StatusOK, `{"status":0}`), nil
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/file/lib1/sp1/docs/a.pdf":
			return &http.Response{
				StatusCode:    http.StatusOK,
				ContentLength: 5,
				Body:          io.NopCloser(bytes.NewReader([]byte("hello"))),
				Header:        make(http.Header),
				Request:       r,
			}, nil
		case r.Method == http.MethodPost && r.URL.Query().Has("multipart"):
			lastStrategy = r.URL.Query().Get("conflict_resolution_strategy")
			return servicetest.JSON(http.StatusOK, `{"confirmKey":"ck","domain":"cos.ap-shanghai.myqcloud.com","path":"/u","uploadId":"id","parts":{"1":{"headers":{}}}}`), nil
		case r.Method == http.MethodPut && r.URL.Host == "cos.ap-shanghai.myqcloud.com":
			return servicetest.JSON(http.StatusOK, ``), nil
		case r.Method == http.MethodPost && r.URL.Query().Has("confirm"):
			return servicetest.JSON(http.StatusOK, `{"status":0}`), nil
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.String())
			return nil, nil
		}
	})

	if code, out, stderr := runTestCLI(t, svc, "pan", "list", "--path", "/docs"); code != 0 || stderr != "" || !strings.Contains(out, "[文件] a.pdf") {
		t.Fatalf("pan list: code=%d out=%q err=%q", code, out, stderr)
	}
	if code, out, stderr := runTestCLI(t, svc, "pan", "info", "--path", "/docs", "--json"); code != 0 || stderr != "" || !strings.Contains(out, `"type":"dir"`) {
		t.Fatalf("pan info: code=%d out=%q err=%q", code, out, stderr)
	}
	if code, out, stderr := runTestCLI(t, svc, "pan", "mkdir", "--path", "/docs/new"); code != 0 || stderr != "" || !strings.Contains(out, "/docs/new") {
		t.Fatalf("pan mkdir: code=%d out=%q err=%q", code, out, stderr)
	}
	if code, _, stderr := runTestCLI(t, svc, "pan", "download", "--path", "/docs/a.pdf"); code == 0 || !strings.Contains(stderr, "confirmSave") {
		t.Fatalf("pan download without confirm should fail: code=%d err=%q", code, stderr)
	}
	if code, out, stderr := runTestCLI(t, svc, "pan", "download", "--path", "/docs/a.pdf", "--confirm-save", "--json"); code != 0 || stderr != "" {
		t.Fatalf("pan download: code=%d out=%q err=%q", code, out, stderr)
	} else {
		var saved struct {
			Path  string `json:"path"`
			Bytes int64  `json:"bytes"`
		}
		if err := json.Unmarshal([]byte(out), &saved); err != nil || saved.Bytes != 5 {
			t.Fatalf("unexpected download json: %q %v", out, err)
		}
	}

	localFile := filepath.Join(t.TempDir(), "up.txt")
	if err := os.WriteFile(localFile, []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out, stderr := runTestCLI(t, svc, "pan", "upload", "--path", "/docs/up.txt", "--file", localFile, "--overwrite"); code != 0 || stderr != "" || lastStrategy != "overwrite" || !strings.Contains(out, "允许覆盖") {
		t.Fatalf("pan upload: code=%d out=%q err=%q strategy=%q", code, out, stderr, lastStrategy)
	}
}
