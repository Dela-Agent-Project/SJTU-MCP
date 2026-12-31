package gui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
)

type memKeyring struct {
	mu   sync.Mutex
	data map[string][]byte
}

func (m *memKeyring) Get(service, account string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.data[service+"\x00"+account]
	if !ok {
		return nil, core.ErrSecretMissing
	}
	return append([]byte(nil), v...), nil
}

func (m *memKeyring) Set(service, account string, secret []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.data == nil {
		m.data = map[string][]byte{}
	}
	m.data[service+"\x00"+account] = append([]byte(nil), secret...)
	return nil
}

func (m *memKeyring) Delete(service, account string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.data, service+"\x00"+account)
	return nil
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func newTestAPI(t *testing.T, rt http.RoundTripper, tab string) *API {
	t.Helper()
	store := &core.Store{
		HomeDir: t.TempDir(),
		Keyring: &memKeyring{},
	}
	svc := services.NewClient(store)
	if rt != nil {
		svc.HTTP = &http.Client{Transport: rt}
	}
	return NewAPI(svc, tab)
}

func TestAPIMetaAndMyGoBind(t *testing.T) {
	api := newTestAPI(t, nil, "agents")
	meta := api.Meta()
	if meta.InitialTab != "agents" {
		t.Fatalf("expected initialTab agents, got %q", meta.InitialTab)
	}
	if len(meta.Services) != 5 {
		t.Fatalf("expected 5 services in Meta, got %d", len(meta.Services))
	}
	if !strings.Contains(meta.ConfigSnippet, `"mcpServers"`) || !strings.Contains(meta.ConfigSnippet, `"mcp"`) {
		t.Fatalf("unexpected configSnippet: %s", meta.ConfigSnippet)
	}
	if meta.RepoURL == "" || meta.OS == "" || meta.Arch == "" {
		t.Fatalf("expected repo/platform metadata, got %+v", meta)
	}

	// Verify zoom clamping, update placeholder, and unconfigured website guard.
	ctx := context.Background()
	if z := api.SetZoom(ctx, 0.2); z != 0.75 {
		t.Fatalf("expected lower clamp 0.75, got %v", z)
	}
	if z := api.SetZoom(ctx, 2.5); z != 1.5 {
		t.Fatalf("expected upper clamp 1.5, got %v", z)
	}
	if z := api.SetZoom(ctx, 1.1); z != 1.1 {
		t.Fatalf("expected zoom 1.1, got %v", z)
	}
	if z := api.GetZoom(ctx); z != 1 {
		t.Fatalf("expected fallback zoom 1 without window, got %v", z)
	}
	if meta.WebsiteURL != "https://sjtumcp.changyo.me" {
		t.Fatalf("expected WebsiteURL https://sjtumcp.changyo.me, got %q", meta.WebsiteURL)
	}
	origOpen := openExternalURL
	var openedSite string
	openExternalURL = func(u string) error {
		openedSite = u
		return nil
	}
	err := api.OpenWebsite()
	openExternalURL = origOpen
	if err != nil || openedSite != "https://sjtumcp.changyo.me" {
		t.Fatalf("expected OpenWebsite to open https://sjtumcp.changyo.me, got %q err=%v", openedSite, err)
	}

	// Ensure MyGO's IPC type validator accepts every exported method signature on *API.
	mygo.BindAs("TestSJTUAPI", api)
}

func TestAPICheckUpdate(t *testing.T) {
	platformKey := runtime.GOOS + "-" + runtime.GOARCH
	origURL := updateManifestURL
	defer func() { updateManifestURL = origURL }()
	updateManifestURL = "https://sjtumcp.changyo.me/download/sjtumcp/latest.json"

	t.Run("newer version available", func(t *testing.T) {
		body := `{"version":"9.0.0","tag":"v9.0.0","assets":{"` + platformKey + `":{"file":"sjtu-mcp-v9.0.0.exe","url":"https://sjtumcp.changyo.me/download/sjtumcp/sjtu-mcp-v9.0.0.exe","size":123,"sha256":"abc"}}}`
		api := newTestAPI(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: 200,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(body)),
				Request:    req,
			}, nil
		}), "")
		upd := api.CheckUpdate(context.Background())
		if !upd.Available || !upd.Configured || upd.LatestVersion != "9.0.0" {
			t.Fatalf("expected available 9.0.0 update, got %+v", upd)
		}
		if upd.DownloadURL != "https://sjtumcp.changyo.me/download/sjtumcp/sjtu-mcp-v9.0.0.exe" {
			t.Fatalf("unexpected download url: %q", upd.DownloadURL)
		}
	})

	t.Run("already latest", func(t *testing.T) {
		body := `{"version":"` + core.Version + `","assets":{}}`
		api := newTestAPI(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: 200,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(body)),
				Request:    req,
			}, nil
		}), "")
		upd := api.CheckUpdate(context.Background())
		if upd.Available || !upd.Configured || upd.LatestVersion != core.Version {
			t.Fatalf("expected up-to-date result, got %+v", upd)
		}
	})

	t.Run("404 clean message", func(t *testing.T) {
		api := newTestAPI(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: 404,
				Body:       io.NopCloser(strings.NewReader(`{"error":"Not found"}`)),
				Request:    req,
			}, nil
		}), "")
		upd := api.CheckUpdate(context.Background())
		if upd.Available || !upd.Configured || !strings.Contains(upd.Message, "暂未发布") {
			t.Fatalf("expected clean 404 message, got %+v", upd)
		}
	})

	t.Run("foreign download url falls back to website", func(t *testing.T) {
		body := `{"version":"9.0.0","assets":{"` + platformKey + `":{"file":"evil.exe","url":"https://evil.example.com/evil.exe"}}}`
		api := newTestAPI(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: 200,
				Body:       io.NopCloser(strings.NewReader(body)),
				Request:    req,
			}, nil
		}), "")
		upd := api.CheckUpdate(context.Background())
		if !upd.Available || upd.DownloadURL != WebsiteURL {
			t.Fatalf("expected fallback to WebsiteURL, got %+v", upd)
		}
	})
}

func TestAPISearchDirectoryAndDoctor(t *testing.T) {
	api := newTestAPI(t, nil, "")
	all := api.SearchDirectory("")
	if len(all) != 11 {
		t.Fatalf("expected 11 directory entries, got %d", len(all))
	}
	hits := api.SearchDirectory("课表")
	if len(hits) == 0 || hits[0].URL != "https://i.sjtu.edu.cn/" {
		t.Fatalf("expected teaching entry for 课表, got %+v", hits)
	}

	report := api.RunDoctor()
	if !report.OK || len(report.Checks) != 3 {
		t.Fatalf("expected healthy doctor report with 3 checks, got %+v", report)
	}
}

func TestAPIOpenExternalAllowlist(t *testing.T) {
	api := newTestAPI(t, nil, "")
	orig := openExternalURL
	defer func() { openExternalURL = orig }()

	var opened []string
	openExternalURL = func(u string) error {
		opened = append(opened, u)
		return nil
	}

	allowed := []string{
		"https://oc.sjtu.edu.cn/profile/settings",
		"https://course.sjtu.plus/api-key",
		"https://shuiyuan.sjtu.edu.cn/tos",
		"https://github.com/Dela-Agent-Project/SJTU-MCP",
	}
	for _, u := range allowed {
		if err := api.OpenExternal(u); err != nil {
			t.Fatalf("expected %s to be allowed, got %v", u, err)
		}
	}
	if len(opened) != len(allowed) {
		t.Fatalf("expected %d opened URLs, got %d", len(allowed), len(opened))
	}

	blocked := []string{
		"http://i.sjtu.edu.cn/",
		"javascript:alert(1)",
		"file:///C:/Windows/System32/calc.exe",
		"https://evil.example.com/",
		"https://oc.sjtu.edu.cn.evil.com/",
		"https://user:pass@oc.sjtu.edu.cn/",
	}
	for _, u := range blocked {
		if err := api.OpenExternal(u); err == nil {
			t.Fatalf("expected %s to be blocked", u)
		}
	}
}

func TestAPITokenLoginAndLogout(t *testing.T) {
	rt := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host == "oc.sjtu.edu.cn" && req.URL.Path == "/api/v1/users/self/profile" {
			if req.Header.Get("Authorization") != "Bearer valid-canvas-token" {
				return &http.Response{
					StatusCode: 401,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(`{"errors":[{"message":"Invalid access token."}]}`)),
					Request:    req,
				}, nil
			}
			return &http.Response{
				StatusCode: 200,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"id":1,"name":"Test"}`)),
				Request:    req,
			}, nil
		}
		return nil, errors.New("unexpected request: " + req.URL.String())
	})

	api := newTestAPI(t, rt, "services")
	ctx := context.Background()

	if _, err := api.LoginToken(ctx, "canvas", "bad-token"); err == nil {
		t.Fatalf("expected invalid canvas token to fail")
	}

	st, err := api.LoginToken(ctx, "canvas", "valid-canvas-token")
	if err != nil || st.State != "connected" {
		t.Fatalf("expected connected state, got %+v err=%v", st, err)
	}

	checked, err := api.CheckOne(ctx, "canvas")
	if err != nil || checked.State != "connected" {
		t.Fatalf("expected CheckOne connected, got %+v err=%v", checked, err)
	}

	if err := api.Logout(ctx, "canvas", false); err != nil {
		t.Fatalf("logout failed: %v", err)
	}
	after, err := api.CheckOne(ctx, "canvas")
	if err != nil || after.State != "signed_out" {
		t.Fatalf("expected signed_out after logout, got %+v err=%v", after, err)
	}
}

func TestMain(m *testing.M) {
	if os.Getenv("SJTU_MCP_LIVE_WEBVIEW") != "1" {
		os.Exit(m.Run())
	}
	if err := runLiveWebViewSmoke(); err != nil {
		fmt.Fprintf(os.Stderr, "live WebView GUI smoke failed: %v\n", err)
		os.Exit(1)
	}
	os.Exit(0)
}

func runLiveWebViewSmoke() error {
	dir, err := os.MkdirTemp("", "sjtu-mcp-gui-smoke-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()

	sub, err := fs.Sub(webAssets, "web")
	if err != nil {
		return err
	}
	store := &core.Store{HomeDir: dir, Keyring: &memKeyring{}}
	api := NewAPI(services.NewClient(store), "services")
	mygo.SetFrontend(sub)
	mygo.Bind(api)

	var (
		consoleErrors []string
		mu            sync.Mutex
		version       string
		serviceCards  int
		agentRows     int
		snippetHasMCP bool
		evalErr       error
	)

	captureDir := os.Getenv("SJTU_MCP_CAPTURE_DIR")
	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:           "sjtu-mcp",
			Width:           820,
			Height:          620,
			Hidden:          captureDir == "",
			BackgroundColor: "light-dark(#f4f4f6, #1a1a1e)",
			URL:             "/",
		})
		win.Page().OnConsoleMessage(func(m mygo.ConsoleMessage) {
			if m.Level == mygo.ConsoleError {
				mu.Lock()
				consoleErrors = append(consoleErrors, m.Text)
				mu.Unlock()
			}
		})
		win.Page().OnDOMReady(func() {
			go func() {
				defer mygo.App.Quit()
				deadline := time.Now().Add(8 * time.Second)
				for time.Now().Before(deadline) {
					val, err := win.Page().Eval(`({
						version: document.querySelector('#app-version')?.textContent || '',
						serviceCards: document.querySelectorAll('#services-list .svc-row').length,
						agentRows: document.querySelectorAll('#agents-list .agent-row').length,
						snippetHasMcp: (document.querySelector('#config-snippet')?.textContent || '').includes('"mcp"')
					})`)
					if err != nil {
						evalErr = err
						return
					}
					if m, ok := val.(map[string]any); ok {
						version, _ = m["version"].(string)
						if f, ok := m["serviceCards"].(float64); ok {
							serviceCards = int(f)
						}
						if f, ok := m["agentRows"].(float64); ok {
							agentRows = int(f)
						}
						snippetHasMCP, _ = m["snippetHasMcp"].(bool)
					}
					if version != "" && serviceCards == 5 && agentRows >= 12 {
						break
					}
					time.Sleep(100 * time.Millisecond)
				}
				if captureDir != "" {
					capture := func(name, script string) {
						if script != "" {
							_, _ = win.Page().Eval(script)
							time.Sleep(260 * time.Millisecond)
						}
						if png, err := win.CapturePage(); err == nil {
							_ = os.WriteFile(filepath.Join(captureDir, name), png, 0o600)
						}
					}
					capture("01-settings-light.png", `document.documentElement.dataset.theme='light'; document.querySelector('#nav button[data-tab="settings"]')?.click(); setTimeout(() => document.querySelector('[data-set-action="check-update"]')?.click(), 60);`)
					capture("02-settings-dark-crimson.png", `document.documentElement.dataset.theme='dark'; document.querySelector('[data-pref-accent="crimson"]')?.click();`)
					capture("03-settings-diagnostics.png", `document.documentElement.dataset.theme='light'; document.querySelector('[data-pref-accent="graphite"]')?.click(); document.querySelector('[data-set-tab="diagnostics"]')?.click();`)
					capture("04-services-blue.png", `document.querySelector('[data-pref-accent="blue"]')?.click(); document.querySelector('#nav button[data-tab="services"]')?.click(); setTimeout(() => document.querySelector('[data-svc-row="canvas"]')?.click(), 60);`)
				}
			}()
		})
	})

	if err := mygo.App.Run(); err != nil {
		return fmt.Errorf("mygo.App.Run: %w", err)
	}
	if evalErr != nil {
		return fmt.Errorf("Eval failed: %w", evalErr)
	}
	mu.Lock()
	errs := append([]string(nil), consoleErrors...)
	mu.Unlock()
	if len(errs) > 0 {
		return fmt.Errorf("JS console errors: %v", errs)
	}
	if version != core.Version || serviceCards != 5 || agentRows < 12 || !snippetHasMCP {
		return fmt.Errorf("unexpected GUI hydration: version=%q serviceCards=%d agentRows=%d snippetHasMCP=%v",
			version, serviceCards, agentRows, snippetHasMCP)
	}
	fmt.Printf("LIVE WEBVIEW SMOKE OK: version=%s serviceCards=%d agentRows=%d snippetHasMCP=%v consoleErrors=0\n",
		version, serviceCards, agentRows, snippetHasMCP)
	return nil
}
