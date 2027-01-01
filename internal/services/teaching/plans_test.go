package teaching

import (
	"archive/zip"
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
)

func TestPlanExtension(t *testing.T) {
	archive := func(names ...string) []byte {
		t.Helper()
		var buf bytes.Buffer
		w := zip.NewWriter(&buf)
		for _, name := range names {
			if _, err := w.Create(name); err != nil {
				t.Fatal(err)
			}
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	if ext := planExtension(archive("[Content_Types].xml", "word/document.xml")); ext != ".docx" {
		t.Fatalf("DOCX extension = %q", ext)
	}
	for _, body := range [][]byte{
		archive("readme.txt"),
		archive("[Content_Types].xml", "ppt/presentation.xml"),
		archive("[Content_Types].xml", "xl/workbook.xml"),
		archive("[Content_Types].xml", "word/document.xml", "word/vbaProject.bin"),
		[]byte("PK\x03\x04bad data"),
	} {
		if ext := planExtension(body); ext != "" {
			t.Errorf("unexpected file extension %q", ext)
		}
	}
}

func TestPlanDownloadChecksAccountAndPreservesFiles(t *testing.T) {
	store := &core.Store{HomeDir: t.TempDir(), Keyring: servicetest.NewKeyring()}
	ctx := t.Context()
	saveLogin := func(value string) {
		t.Helper()
		jar := core.NewCookieJar([]core.CookieRecord{{Name: "sid", Value: value, Domain: "i.sjtu.edu.cn", Path: "/"}})
		if err := store.SaveTeachingSession(ctx, jar); err != nil {
			t.Fatal(err)
		}
	}
	saveLogin("first")
	dir, err := store.DownloadDir()
	if err != nil {
		t.Fatal(err)
	}
	original := filepath.Join(dir, "计划.pdf")
	if err := os.WriteFile(original, []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	changeLogin := true
	c := &Client{Session: account.Session{Store: store, HTTP: core.NewManualHTTPClient(), Now: time.Now}}
	c.HTTP = &http.Client{Transport: servicetest.Transport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path == "/xtgl/file_cxDownFile.html" {
			if changeLogin {
				saveLogin("second")
			}
			return servicetest.JSON(200, "%PDF-1.7\ntest"), nil
		}
		return servicetest.JSON(200, `{"totalResult":1,"totalPage":1,"items":[{"jxzxjhxx_id":"doc","njdm":"2025","zymc":"计算机","fjm":"计划.pdf","fjsclj":"path"}]}`), nil
	})}
	q := DownloadPlanQuery{ProgramQuery: ProgramQuery{Cohort: "2025"}, ProgramID: "doc"}
	if _, err := c.DownloadPlan(ctx, q); !core.IsFailureCode(err, core.ErrChanged) {
		t.Fatalf("expected account change, got %v", err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
		t.Fatalf("account changed during download: %v, %v", files, err)
	}
	changeLogin = false
	for range 2 {
		if _, err := c.DownloadPlan(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 3 {
		t.Fatalf("duplicate downloads: %v, %v", files, err)
	}
	if data, err := os.ReadFile(original); err != nil || string(data) != "existing" {
		t.Errorf("original file was replaced: %q %v", data, err)
	}
}
