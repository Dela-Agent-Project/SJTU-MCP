package pan

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/account"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
)

func TestMultipartTransfer(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample")
	if e := os.WriteFile(path, make([]byte, chunk+7), 0600); e != nil {
		t.Fatal(e)
	}
	f, e := account.OpenUpload(path, 2*chunk)
	if e != nil {
		t.Fatal(e)
	}
	defer f.File.Close()
	s := space{"lib", "space", "access"}
	c := &Client{account.Session{HTTP: core.NewManualHTTPClient()}}
	confirmed := false
	var parts []int
	c.HTTP.Transport = servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query()
		switch {
		case r.Method == "POST" && q.Has("multipart"):
			if q.Get("access_token") != s.Token || q.Get("conflict_resolution_strategy") != "ask" {
				t.Fatal("bad init")
			}
			return servicetest.JSON(200, `{"confirmKey":"tmp","uploadId":"u","domain":"storage.sjtu.edu.cn","path":"/file","parts":{"1":{"headers":{"Cookie":"bad","Authorization":"signed"}},"2":{"headers":{"Authorization":"signed"}}}}`), nil
		case r.Method == "PUT" && r.URL.Host == "storage.sjtu.edu.cn":
			if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "signed" || q.Has("access_token") {
				t.Fatal("bad storage headers")
			}
			b, _ := io.ReadAll(r.Body)
			parts = append(parts, len(b))
			return servicetest.JSON(200, ""), nil
		case r.Method == "POST" && q.Has("confirm"):
			confirmed = true
			return servicetest.JSON(200, `{"status":0}`), nil
		}
		t.Fatal("unexpected request")
		return nil, nil
	})
	if e = c.uploadParts(t.Context(), s, "中文/sample", "ask", f); e != nil || !confirmed || len(parts) != 2 || parts[0] != chunk || parts[1] != 7 {
		t.Fatal(parts, confirmed, e)
	}
	if _, e := clean("../file"); e == nil {
		t.Fatal("accepted parent path")
	}
}
