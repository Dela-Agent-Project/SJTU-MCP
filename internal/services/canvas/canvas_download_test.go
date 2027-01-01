package canvas

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
)

const (
	docURL        = "/files/43/download?download_frd=1&verifier=secret-marker"
	docPath       = "/api/v1/courses/8/files/43"
	assignmentURL = canvasOrigin + "/api/v1/courses/8/assignments?assignment_ids%5B%5D=6&override_assignment_dates=true"
)

func canvasDocMeta(name string, n int) string {
	return fmt.Sprintf(`{"id":43,"filename":%q,"display_name":"secret-marker.pdf","size":%d,"url":%q,"locked_for_user":false,"hidden_for_user":false}`, name, n, docURL)
}

func canvasDownloadClient(t *testing.T, handler servicetest.Transport) *Client {
	t.Helper()
	s := &core.Store{HomeDir: t.TempDir(), Keyring: servicetest.NewKeyring()}
	if err := s.SaveToken(t.Context(), core.ServiceCanvas, "fixture-canvas"); err != nil {
		t.Fatal(err)
	}
	jar, _ := cookiejar.New(nil)
	for _, host := range []string{canvasOrigin, servicetest.StorageURL} {
		u, _ := url.Parse(host)
		jar.SetCookies(u, []*http.Cookie{{Name: "cookie", Value: "secret-marker", Path: "/"}})
	}
	return &Client{Session: account.Session{Store: s, HTTP: &http.Client{Jar: jar, Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.Header.Get("Cookie") != "" || r.Referer() != "" {
			t.Fatal("unexpected header or method")
		}
		switch r.URL.String() {
		case canvasOrigin + docPath, canvasOrigin + docURL, assignmentURL:
			if r.Header.Get("Authorization") != "Bearer fixture-canvas" {
				t.Fatal("missing token")
			}
		case servicetest.StorageURL:
			if r.Header.Get("Authorization") != "" || r.Header.Get("Accept-Encoding") != "identity" {
				t.Fatal("storage request exposed credentials or requested compression")
			}
		default:
			t.Fatalf("unexpected request to %s", r.URL.Host)
		}
		return handler(r)
	})}}}
}

func documentSample(t *testing.T, paths ...string) string {
	t.Helper()
	var buf bytes.Buffer
	archive := zip.NewWriter(&buf)
	for _, name := range paths {
		if _, err := archive.Create(name); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func TestDownloadCanvasDocuments(t *testing.T) {
	tests := map[string]string{
		".pdf":  servicetest.PDFSample,
		".docx": documentSample(t, "[Content_Types].xml", "word/document.xml"),
		".pptx": documentSample(t, "[Content_Types].xml", "ppt/presentation.xml"),
		".xlsx": documentSample(t, "[Content_Types].xml", "xl/workbook.xml"),
	}
	for ext, body := range tests {
		t.Run(ext[1:], func(t *testing.T) {
			calls := 0
			c := canvasDownloadClient(t, func(r *http.Request) (*http.Response, error) {
				calls++
				switch r.URL.Path {
				case docPath:
					return servicetest.JSON(200, canvasDocMeta("../../secret-marker"+strings.ToUpper(ext), len(body))), nil
				case "/files/43/download":
					resp := servicetest.JSON(302, "")
					resp.Header.Set("Location", servicetest.StorageURL)
					return resp, nil
				default:
					resp := servicetest.JSON(200, body)
					resp.ContentLength = int64(len(body))
					resp.Header.Set("Content-Disposition", `attachment;filename="../secret-marker.exe"`)
					return resp, nil
				}
			})
			q := CanvasDownloadQuery{Course: 8, File: 43, ConfirmSave: true}
			dir, _ := c.Store.DownloadDir()
			prev := ""
			for range 2 {
				out, text, err := c.DownloadCanvasFile(t.Context(), q)
				if err != nil || out == nil || out.Bytes != int64(len(body)) || !strings.HasSuffix(out.Path, "-canvas-8-43"+ext) || filepath.Dir(out.Path) != dir || prev == out.Path {
					t.Fatalf("%+v %q %v", out, text, err)
				}
				raw, _ := json.Marshal(out)
				if strings.Contains(string(raw)+text, "secret-marker") {
					t.Fatal("sensitive name or signed URL exposed")
				}
				if data, err := os.ReadFile(out.Path); err != nil || string(data) != body {
					t.Fatalf("download: %v", err)
				}
				prev = out.Path
			}
			if files, _ := os.ReadDir(dir); len(files) != 2 || calls != 6 {
				t.Fatalf("files=%d calls=%d", len(files), calls)
			}
		})
	}
}

func TestCanvasAssignmentDownloadRechecksLink(t *testing.T) {
	const linked = `[{"id":6,"course_id":8,"name":"作业","published":true,"locked_for_user":true,
		"lock_info":{"can_view":true},"description":"<a href='/courses/8/files/43?wrap=1'>题目</a>"}]`
	meta := strings.Replace(canvasDocMeta("doc.pdf", len(servicetest.PDFSample)), `"hidden_for_user":false`, `"hidden_for_user":true`, 1)
	for _, tc := range []struct {
		name, assignment, file string
		calls                  int
		wantErr                core.FailureCode
	}{
		{"linked hidden file", linked, meta, 4, ""},
		{"unreadable", strings.Replace(linked, `"can_view":true`, `"can_view":false`, 1), meta, 1, core.ErrDenied},
		{"unpublished", strings.Replace(linked, `"published":true`, `"published":false`, 1), meta, 1, core.ErrDenied},
		{"wrong assignment", strings.Replace(linked, `"id":6`, `"id":7`, 1), meta, 1, core.ErrResponse},
		{"other course", strings.Replace(linked, "/courses/8/", "/courses/9/", 1), meta, 1, core.ErrDenied},
		{"replaced link", strings.Replace(linked, "/files/43", "/files/44", 1), meta, 1, core.ErrDenied},
		{"hidden link", strings.Replace(linked, "<a ", "<a style='display:none' ", 1), meta, 1, core.ErrDenied},
		{"locked file", linked, strings.Replace(meta, `"locked_for_user":false`, `"locked_for_user":true`, 1), 2, core.ErrDenied},
		{"missing visibility", linked, strings.Replace(meta, "hidden_for_user", "hidden", 1), 2, core.ErrResponse},
		{"wrong file", linked, strings.Replace(meta, `"id":43`, `"id":44`, 1), 2, core.ErrResponse},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			c := canvasDownloadClient(t, func(r *http.Request) (*http.Response, error) {
				calls++
				switch r.URL.String() {
				case assignmentURL:
					return servicetest.JSON(200, tc.assignment), nil
				case canvasOrigin + docPath:
					return servicetest.JSON(200, tc.file), nil
				case canvasOrigin + docURL:
					resp := servicetest.JSON(302, "")
					resp.Header.Set("Location", servicetest.StorageURL)
					return resp, nil
				default:
					resp := servicetest.JSON(200, servicetest.PDFSample)
					resp.ContentLength = int64(len(servicetest.PDFSample))
					return resp, nil
				}
			})
			q := CanvasDownloadQuery{Course: 8, Assignment: new(6), File: 43, ConfirmSave: true}
			out, text, err := c.DownloadCanvasFile(t.Context(), q)
			if calls != tc.calls || strings.Contains(text, "secret-marker") {
				t.Fatal(calls, text, err)
			}
			if tc.wantErr != "" {
				if !core.IsFailureCode(err, tc.wantErr) || out != nil || text != "" {
					t.Fatal(out, text, err)
				}
				return
			}
			if err != nil || out == nil || out.File != 43 {
				t.Fatal(out, err)
			}
			if data, err := os.ReadFile(out.Path); err != nil || string(data) != servicetest.PDFSample {
				t.Fatal(err)
			}
		})
	}
}

func TestCanvasDownloadScope(t *testing.T) {
	q := CanvasDownloadQuery{Course: 8, File: 43}
	if got := canvasDownloadURL(canvasOrigin+"/courses/8"+docURL, q); got != canvasOrigin+"/courses/8"+docURL {
		t.Fatal(got)
	}
	for _, raw := range []string{"/courses/9" + docURL, "/files/44/download", "//other.example" + docURL, "https://oc.sjtu.edu.cn.example.org" + docURL, "https://oc.sjtu.edu.cn:8443" + docURL, "https://user@oc.sjtu.edu.cn" + docURL, "http://oc.sjtu.edu.cn" + docURL, docURL + "&next=other", docURL + "&verifier=secret-marker", "/files/43/../download", "/files/43%2Fdownload", docURL + "#fragment"} {
		if canvasDownloadURL(raw, q) != "" {
			t.Fatalf("accepted %s", raw)
		}
	}
	c := canvasDownloadClient(t, func(*http.Request) (*http.Response, error) { t.Fatal("unconfirmed network request"); return nil, nil })
	for _, assignment := range []*int{nil, new(6)} {
		q.Assignment = assignment
		if out, text, err := c.DownloadCanvasFile(t.Context(), q); out != nil || text != "" || !core.IsFailureCode(err, core.ErrUsage) {
			t.Fatal("missing confirmation accepted")
		}
	}
}

func TestCanvasDownloadFailures(t *testing.T) {
	meta := canvasDocMeta("course.pdf", len(servicetest.PDFSample))
	for name, change := range map[string][2]string{
		"different file":      {`"id":43`, `"id":44`},
		"hidden":              {`"hidden_for_user":false`, `"hidden_for_user":true`},
		"locked":              {`"locked_for_user":false`, `"locked_for_user":true`},
		"missing permissions": {"locked_for_user", "locked"},
		"unexpected target":   {docURL, "https://other.example/" + docURL},
		"oversized":           {fmt.Sprintf(`"size":%d`, len(servicetest.PDFSample)), `"size":104857601`},
		"unsupported":         {"pdf", "exe"},
	} {
		t.Run(name, func(t *testing.T) {
			c := canvasDownloadClient(t, func(r *http.Request) (*http.Response, error) {
				if r.URL.Path != docPath {
					t.Fatal("invalid metadata allowed download")
				}
				return servicetest.JSON(200, strings.ReplaceAll(meta, change[0], change[1])), nil
			})
			if out, text, err := c.DownloadCanvasFile(t.Context(), CanvasDownloadQuery{Course: 8, File: 43, ConfirmSave: true}); out != nil || text != "" || err == nil || strings.Contains(err.Error(), "secret-marker") {
				t.Fatal(out, text, err)
			}
		})
	}
	for _, where := range []string{
		"https://other.sjtu.edu.cn/file?X-Amz-Signature=secret-marker",
		"https://s3.jcloud.sjtu.edu.cn.other.example/file?X-Amz-Signature=secret-marker",
		"http://s3.jcloud.sjtu.edu.cn/file?X-Amz-Signature=secret-marker",
		"https://s3.jcloud.sjtu.edu.cn/file",
		"https://user@s3.jcloud.sjtu.edu.cn/file?X-Amz-Signature=secret-marker",
		"/login", servicetest.StorageURL + "#frag",
	} {
		c := canvasDownloadClient(t, func(r *http.Request) (*http.Response, error) {
			if r.URL.Path == docPath {
				return servicetest.JSON(200, meta), nil
			}
			resp := servicetest.JSON(302, "")
			resp.Header.Set("Location", where)
			return resp, nil
		})
		if out, text, err := c.DownloadCanvasFile(t.Context(), CanvasDownloadQuery{Course: 8, File: 43, ConfirmSave: true}); out != nil || text != "" || !core.IsFailureCode(err, core.ErrResponse) {
			t.Fatalf("invalid location accepted: %s", where)
		}
	}
}

func TestCanvasTempCleanupWarning(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".canvas-123.part")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "marker"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if warning := removeCanvasTemp(path); !strings.Contains(warning, "downloads/.canvas-123.part") || !strings.Contains(warning, "明文") || strings.Contains(warning, dir) {
		t.Fatalf("unsafe or missing cleanup warning: %q", warning)
	}
	if warning := removeCanvasTemp(filepath.Join(dir, "absent")); warning != "" {
		t.Fatal(warning)
	}
}

func TestCanvasDownloadIncompleteOrChangedAccount(t *testing.T) {
	macro := documentSample(t, "[Content_Types].xml", "ppt/presentation.xml", "ppt/vbaProject.bin")
	for _, name := range []string{"short", "extra", "header", "login page", "change", "network", "redirect", "macro", "denied", "unavailable"} {
		t.Run(name, func(t *testing.T) {
			var c *Client
			c = canvasDownloadClient(t, func(r *http.Request) (*http.Response, error) {
				switch r.URL.Path {
				case docPath:
					if name == "macro" {
						return servicetest.JSON(200, canvasDocMeta("slides.pptx", len(macro))), nil
					}
					return servicetest.JSON(200, canvasDocMeta("course.pdf", len(servicetest.PDFSample))), nil
				case "/files/43/download":
					resp := servicetest.JSON(302, "")
					resp.Header.Set("Location", servicetest.StorageURL)
					return resp, nil
				}
				payload := servicetest.PDFSample
				var reported int64 = -1
				switch name {
				case "short":
					payload = payload[:10]
				case "extra":
					payload += "more"
				case "header":
					reported = 100
				case "login page":
					payload = strings.Repeat("x", len(servicetest.PDFSample))
				case "change":
					if err := c.Store.SaveToken(t.Context(), core.ServiceCanvas, "another-account"); err != nil {
						t.Fatal(err)
					}
				case "network":
					return nil, errors.New("secret-marker")
				case "denied":
					return servicetest.JSON(403, "secret-marker"), nil
				case "unavailable":
					return servicetest.JSON(503, "secret-marker"), nil
				case "redirect":
					resp := servicetest.JSON(302, "")
					resp.Header.Set("Location", "https://other.example/secret-marker")
					return resp, nil
				case "macro":
					payload = macro
				}
				resp := servicetest.JSON(200, payload)
				resp.ContentLength = reported
				return resp, nil
			})
			dir, _ := c.Store.DownloadDir()
			q := CanvasDownloadQuery{Course: 8, File: 43, ConfirmSave: true}
			out, text, err := c.DownloadCanvasFile(t.Context(), q)
			if err == nil || out != nil || text != "" || strings.Contains(err.Error(), "secret-marker") || name == "change" && !core.IsFailureCode(err, core.ErrChanged) {
				t.Fatal(out, text, err)
			}
			if name == "denied" && !core.IsFailureCode(err, core.ErrDenied) || name == "unavailable" && !core.IsFailureCode(err, core.ErrResponse) {
				t.Fatal(err)
			}
			if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
				t.Fatalf("leftover files %v %v", files, err)
			}
		})
	}
}
