package pan

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
)

func newTestClient(t *testing.T, rt http.RoundTripper) *Client {
	t.Helper()
	store := &core.Store{HomeDir: t.TempDir(), Keyring: servicetest.NewKeyring()}
	return &Client{Session: account.Session{Store: store, HTTP: &http.Client{Transport: rt}}}
}

func personalOK() *http.Response {
	return servicetest.JSON(http.StatusOK, `{"libraryId":"lib1","spaceId":"sp1","accessToken":"atk1"}`)
}

func TestPanConnectCheckListInfoMkdir(t *testing.T) {
	var sawMkdirStrategy string
	pageCalls := 0
	mkdirStatus := http.StatusOK
	mkdirBody := `{"status":0}`
	c := newTestClient(t, servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/user/v1/sign-in/verify-account-login/xpw8ou8y":
			if r.URL.Query().Get("credential") != "sso-code-1" || r.URL.Query().Get("type") != "sso" {
				t.Fatalf("unexpected verify query: %s", r.URL.RawQuery)
			}
			return servicetest.JSON(http.StatusOK, `{"userToken":"utok-1"}`), nil
		case r.Method == http.MethodPost && r.URL.Path == "/user/v1/space/1/personal":
			if r.URL.Query().Get("user_token") != "utok-1" {
				return servicetest.JSON(http.StatusUnauthorized, `{}`), nil
			}
			return personalOK(), nil
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/directory/lib1/sp1/courses":
			if r.URL.Query().Has("info") {
				return servicetest.JSON(http.StatusOK, `{"name":"courses\u001b[31m","type":"dir","creationTime":"2026-09-01T02:00:00Z","modificationTime":"2026-09-02T03:30:00Z"}`), nil
			}
			pageCalls++
			if pageCalls == 1 {
				items := make([]map[string]any, 200)
				for i := range items {
					items[i] = map[string]any{"name": "f" + strconv.Itoa(i), "type": "file", "size": 1024}
				}
				items[0] = map[string]any{"name": "notes\n.pdf", "type": "file", "size": 2048, "modificationTime": "2026-09-03T04:00:00Z"}
				b, _ := json.Marshal(map[string]any{"contents": items, "totalNum": 201})
				return servicetest.JSON(http.StatusOK, string(b)), nil
			}
			return servicetest.JSON(http.StatusOK, `{"contents":[{"name":"sub","type":"dir"}],"totalNum":201}`), nil
		case r.Method == http.MethodPut && r.URL.Path == "/api/v1/directory/lib1/sp1/courses/newdir":
			sawMkdirStrategy = r.URL.Query().Get("conflict_resolution_strategy")
			return servicetest.JSON(mkdirStatus, mkdirBody), nil
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.String())
			return nil, nil
		}
	}))

	// Connect verifies and stores token.
	if err := c.Connect(t.Context(), "sso-code-1"); err != nil {
		t.Fatal(err)
	}
	if err := c.Check(t.Context(), "utok-1"); err != nil {
		t.Fatal(err)
	}
	if err := c.Check(t.Context(), "bad"); !core.IsFailureCode(err, core.ErrExpired) {
		t.Fatalf("expected ErrExpired, got %v", err)
	}

	// List paginates across 2 pages and returns readable Chinese text.
	listing, text, err := c.List(t.Context(), PanPathQuery{Path: "/courses"})
	if err != nil {
		t.Fatal(err)
	}
	if pageCalls != 2 || len(listing.Items) != 201 {
		t.Fatalf("expected 2 pages / 201 items, got pages=%d items=%d", pageCalls, len(listing.Items))
	}
	if !strings.Contains(text, "[目录] sub") || !strings.Contains(text, "[文件] notes .pdf") || !strings.Contains(text, "2.0 KiB") {
		t.Fatalf("unexpected listing text:\n%s", text)
	}
	if strings.HasPrefix(strings.TrimSpace(text), "{") {
		t.Fatal("List must return human-readable text, not raw JSON")
	}

	// Path validation rejects traversal and control chars.
	for _, bad := range []string{"../etc", "/a/../b", "/a/./b", "/a//b", "/a\\b", "/a\x00b"} {
		if _, _, err := c.List(t.Context(), PanPathQuery{Path: bad}); !core.IsFailureCode(err, core.ErrUsage) {
			t.Fatalf("bad path %q should fail, got %v", bad, err)
		}
	}

	// Info returns sanitized Chinese metadata summary.
	entry, infoText, err := c.Info(t.Context(), PanPathQuery{Path: "/courses"})
	if err != nil {
		t.Fatal(err)
	}
	if entry.Type != "dir" || strings.Contains(entry.Name, "\x1b") || !strings.Contains(infoText, "目录") {
		t.Fatalf("unexpected info: %+v text=%q", entry, infoText)
	}

	// Mkdir rejects root path.
	if _, _, err := c.Mkdir(t.Context(), PanPathQuery{Path: "/"}); !core.IsFailureCode(err, core.ErrUsage) {
		t.Fatalf("root mkdir should fail, got %v", err)
	}

	// Mkdir succeeds with conflict_resolution_strategy=ask.
	res, mkdirText, err := c.Mkdir(t.Context(), PanPathQuery{Path: "/courses/newdir"})
	if err != nil {
		t.Fatal(err)
	}
	if sawMkdirStrategy != "ask" || res.Action != "mkdir" || !strings.Contains(mkdirText, "/courses/newdir") {
		t.Fatalf("unexpected mkdir result: strategy=%q res=%+v text=%q", sawMkdirStrategy, res, mkdirText)
	}

	// Mkdir 409 conflict.
	mkdirStatus = http.StatusConflict
	mkdirBody = `{"status":409}`
	if _, _, err := c.Mkdir(t.Context(), PanPathQuery{Path: "/courses/newdir"}); !core.IsFailureCode(err, core.ErrDenied) || !strings.Contains(err.Error(), "冲突") {
		t.Fatalf("expected 409 conflict failure, got %v", err)
	}

	// Mkdir 500 returns Uncertain.
	mkdirStatus = http.StatusInternalServerError
	mkdirBody = `{"status":500}`
	if _, _, err := c.Mkdir(t.Context(), PanPathQuery{Path: "/courses/newdir"}); !core.IsFailureCode(err, core.ErrResponse) || !strings.Contains(err.Error(), "不要自动重试") {
		t.Fatalf("expected Uncertain on 500, got %v", err)
	}
}

func TestPanDownload(t *testing.T) {
	payload := []byte("large pan file payload")
	var redirectURL string
	sawTokenOnStorage := false
	c := newTestClient(t, servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/user/v1/space/1/personal":
			return personalOK(), nil
		case r.URL.Host == "pan.sjtu.edu.cn" && r.URL.Path == "/api/v1/file/lib1/sp1/docs/report.pdf":
			resp := servicetest.JSON(http.StatusFound, ``)
			resp.Header.Set("Location", redirectURL)
			return resp, nil
		case r.URL.Host == "cos.ap-shanghai.myqcloud.com":
			if r.URL.Query().Has("access_token") || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
				sawTokenOnStorage = true
			}
			return &http.Response{
				StatusCode:    http.StatusOK,
				ContentLength: int64(len(payload)),
				Body:          io.NopCloser(bytes.NewReader(payload)),
				Header:        make(http.Header),
				Request:       r,
			}, nil
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.String())
			return nil, nil
		}
	}))
	if err := c.Store.SaveToken(t.Context(), core.ServicePan, "utok-1"); err != nil {
		t.Fatal(err)
	}

	// ConfirmSave=false refused cleanly.
	if _, _, err := c.Download(t.Context(), PanDownloadQuery{Path: "/docs/report.pdf", ConfirmSave: false}); !core.IsFailureCode(err, core.ErrUsage) || !strings.Contains(err.Error(), "confirmSave") {
		t.Fatalf("expected confirmSave refusal, got %v", err)
	}

	// External redirect blocked.
	redirectURL = "https://evil.example.com/report.pdf"
	if _, _, err := c.Download(t.Context(), PanDownloadQuery{Path: "/docs/report.pdf", ConfirmSave: true}); !core.IsFailureCode(err, core.ErrDenied) {
		t.Fatalf("external redirect should be denied, got %v", err)
	}

	// Allowed COS redirect downloads without leaking credentials.
	redirectURL = "https://cos.ap-shanghai.myqcloud.com/object/report.pdf?sign=abc"
	saved, text, err := c.Download(t.Context(), PanDownloadQuery{Path: "/docs/report.pdf", ConfirmSave: true})
	if err != nil {
		t.Fatal(err)
	}
	if sawTokenOnStorage {
		t.Fatal("credentials leaked to object storage redirect")
	}
	if saved.Bytes != int64(len(payload)) || !strings.HasSuffix(saved.Path, "report.pdf") || !strings.Contains(text, "/docs/report.pdf") {
		t.Fatalf("unexpected download result: %+v text=%q", saved, text)
	}
	got, err := os.ReadFile(saved.Path)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("downloaded content mismatch: %q %v", got, err)
	}
}

func TestPanUploadSingleMultiAndSecurity(t *testing.T) {
	dir := t.TempDir()
	singlePath := filepath.Join(dir, "small.txt")
	smallData := []byte("small upload body")
	if err := os.WriteFile(singlePath, smallData, 0o600); err != nil {
		t.Fatal(err)
	}

	multiPath := filepath.Join(dir, "big.bin")
	bigData := bytes.Repeat([]byte("abcdefgh"), (uploadChunkSize+256)/8+1)[:uploadChunkSize+256]
	if err := os.WriteFile(multiPath, bigData, 0o600); err != nil {
		t.Fatal(err)
	}

	var strategies []string
	var uploadedParts map[string][]byte
	var sawStrippedHeader bool
	var confirmCount int
	ticketHost := "cos.ap-shanghai.myqcloud.com"

	c := newTestClient(t, servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/user/v1/space/1/personal":
			return personalOK(), nil
		case r.Method == http.MethodPost && r.URL.Query().Has("multipart"):
			strategies = append(strategies, r.URL.Query().Get("conflict_resolution_strategy"))
			var body struct {
				PartNumberRange []int `json:"partNumberRange"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			parts := map[string]any{}
			for _, n := range body.PartNumberRange {
				parts[strconv.Itoa(n)] = map[string]any{
					"headers": map[string]string{
						"Authorization":       "cos-sig",
						"Cookie":              "should-strip",
						"Proxy-Authorization": "should-strip",
						"Host":                "evil-host",
						"Content-Length":      "999999",
					},
				}
			}
			b, _ := json.Marshal(map[string]any{
				"confirmKey": "ck-1",
				"domain":     ticketHost,
				"path":       "/upload/obj",
				"uploadId":   "uid-1",
				"parts":      parts,
			})
			return servicetest.JSON(http.StatusOK, string(b)), nil
		case r.Method == http.MethodPut && r.URL.Host == ticketHost:
			if r.Header.Get("Cookie") != "" || r.Header.Get("Proxy-Authorization") != "" {
				sawStrippedHeader = true
			}
			if r.Header.Get("Authorization") != "cos-sig" {
				t.Fatalf("missing COS Authorization header: %v", r.Header)
			}
			data, _ := io.ReadAll(r.Body)
			uploadedParts[r.URL.Query().Get("partNumber")] = data
			return servicetest.JSON(http.StatusOK, ``), nil
		case r.Method == http.MethodPost && r.URL.Query().Has("confirm"):
			strategies = append(strategies, r.URL.Query().Get("conflict_resolution_strategy"))
			confirmCount++
			return servicetest.JSON(http.StatusOK, `{"status":0}`), nil
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.String())
			return nil, nil
		}
	}))
	if err := c.Store.SaveToken(t.Context(), core.ServicePan, "utok-1"); err != nil {
		t.Fatal(err)
	}

	// Single-chunk upload with default strategy "ask".
	uploadedParts = map[string][]byte{}
	res, text, err := c.Upload(t.Context(), PanUploadQuery{Path: "/docs/small.txt", LocalPath: singlePath})
	if err != nil {
		t.Fatal(err)
	}
	if sawStrippedHeader {
		t.Fatal("sensitive headers were not stripped")
	}
	if res.Overwrite || !bytes.Equal(uploadedParts["1"], smallData) || !strings.Contains(text, "默认不覆盖") {
		t.Fatalf("unexpected single upload: res=%+v text=%q", res, text)
	}
	if len(strategies) != 2 || strategies[0] != "ask" || strategies[1] != "ask" {
		t.Fatalf("expected ask strategies, got %v", strategies)
	}

	// Multi-chunk upload with overwrite=true.
	strategies = nil
	uploadedParts = map[string][]byte{}
	res2, text2, err := c.Upload(t.Context(), PanUploadQuery{Path: "/docs/big.bin", LocalPath: multiPath, Overwrite: true})
	if err != nil {
		t.Fatal(err)
	}
	if !res2.Overwrite || len(uploadedParts) != 2 || !strings.Contains(text2, "允许覆盖") {
		t.Fatalf("unexpected multi upload: res=%+v parts=%d text=%q", res2, len(uploadedParts), text2)
	}
	want := sha256.Sum256(bigData)
	gotCombined := append(append([]byte(nil), uploadedParts["1"]...), uploadedParts["2"]...)
	if sha256.Sum256(gotCombined) != want {
		t.Fatal("uploaded multipart data mismatch")
	}
	if len(strategies) != 2 || strategies[0] != "overwrite" || strategies[1] != "overwrite" {
		t.Fatalf("expected overwrite strategies, got %v", strategies)
	}

	// Evil upload domain must be rejected.
	ticketHost = "evil.example.com"
	if _, _, err := c.Upload(t.Context(), PanUploadQuery{Path: "/docs/small.txt", LocalPath: singlePath}); !core.IsFailureCode(err, core.ErrResponse) {
		t.Fatalf("evil upload host should fail, got %v", err)
	}
	_ = confirmCount
}

func TestPanUploadDetectsModifiedFileMidTransfer(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mut.bin")
	orig := []byte("original-content")
	if err := os.WriteFile(path, orig, 0o600); err != nil {
		t.Fatal(err)
	}
	mutated := false
	c := newTestClient(t, servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/user/v1/space/1/personal":
			return personalOK(), nil
		case r.Method == http.MethodPost && r.URL.Query().Has("multipart"):
			if !mutated {
				mutated = true
				_ = os.WriteFile(path, []byte("tampered-content"), 0o600)
			}
			return servicetest.JSON(http.StatusOK, `{"confirmKey":"ck","domain":"cos.ap-shanghai.myqcloud.com","path":"/u","uploadId":"id","parts":{"1":{"headers":{}}}}`), nil
		default:
			t.Fatalf("unexpected request after tamper: %s %s", r.Method, r.URL.String())
			return nil, nil
		}
	}))
	if err := c.Store.SaveToken(t.Context(), core.ServicePan, "utok-1"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.Upload(t.Context(), PanUploadQuery{Path: "/docs/mut.bin", LocalPath: path}); !core.IsFailureCode(err, core.ErrChanged) {
		t.Fatalf("expected ErrChanged when file mutates mid-upload, got %v", err)
	}
}

func TestIsPanStorageURL(t *testing.T) {
	for _, okURL := range []string{
		"https://pan.sjtu.edu.cn/a",
		"https://s3.jcloud.sjtu.edu.cn/a",
		"https://bucket.cos.ap-shanghai.myqcloud.com/a",
		"https://bucket.tencentcos.cn/a",
	} {
		u, _ := parseURL(okURL)
		if !isPanStorageURL(u) {
			t.Errorf("expected allowed: %s", okURL)
		}
	}
	for _, badURL := range []string{
		"http://pan.sjtu.edu.cn/a",
		"https://user@pan.sjtu.edu.cn/a",
		"https://pan.sjtu.edu.cn:8443/a",
		"https://badmyqcloud.com/a",
		"https://pan.sjtu.edu.cn.evil.com/a",
		"https://evil.example/a",
	} {
		u, _ := parseURL(badURL)
		if isPanStorageURL(u) {
			t.Errorf("expected blocked: %s", badURL)
		}
	}
}

func parseURL(raw string) (*url.URL, error) { return url.Parse(raw) }
