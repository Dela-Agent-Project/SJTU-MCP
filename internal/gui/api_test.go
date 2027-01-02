package gui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/mcpserver"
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

func TestMainWindowSize(t *testing.T) {
	for _, tc := range []struct {
		name                string
		work                mygo.Rectangle
		width, height       int
		minWidth, minHeight int
	}{
		{"large display", mygo.Rectangle{Width: 1920, Height: 1040}, 1500, 1000, 640, 480},
		{"exact fit", mygo.Rectangle{Width: 1500, Height: 1000}, 1500, 1000, 640, 480},
		{"1080p at 150%", mygo.Rectangle{Width: 1280, Height: 680}, 1248, 648, 640, 480},
		{"top taskbar", mygo.Rectangle{Y: 40, Width: 1536, Height: 824}, 1500, 792, 640, 480},
		{"near minimum", mygo.Rectangle{Width: 660, Height: 500}, 640, 480, 640, 480},
		{"below minimum", mygo.Rectangle{Width: 600, Height: 440}, 600, 440, 600, 440},
		{"unknown work area", mygo.Rectangle{}, 1500, 1000, 640, 480},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts := mainWindowOptionsFor(tc.work)
			if opts.Width != tc.width || opts.Height != tc.height || opts.MinWidth != tc.minWidth || opts.MinHeight != tc.minHeight {
				t.Fatalf("got %dx%d (min %dx%d), want %dx%d (min %dx%d)",
					opts.Width, opts.Height, opts.MinWidth, opts.MinHeight, tc.width, tc.height, tc.minWidth, tc.minHeight)
			}
		})
	}
}

func TestAPIMetaAndMyGoBind(t *testing.T) {
	api := newTestAPI(t, nil, "agents")
	meta := api.Meta()
	if opts := mainWindowOptionsFor(mygo.Rectangle{}); meta.Name != "SJTU-MCP" || opts.Title != meta.Name {
		t.Fatalf("unexpected app name %q or window title %q", meta.Name, opts.Title)
	}
	if meta.InitialTab != "agents" {
		t.Fatalf("expected initialTab agents, got %q", meta.InitialTab)
	}
	if len(meta.Services) != len(services.AccountServices()) {
		t.Fatalf("expected %d services in Meta, got %d", len(services.AccountServices()), len(meta.Services))
	}
	if !strings.Contains(meta.ConfigSnippet, `"mcpServers"`) || !strings.Contains(meta.ConfigSnippet, `"mcp"`) {
		t.Fatalf("unexpected configSnippet: %s", meta.ConfigSnippet)
	}
	if meta.RepoURL == "" || meta.OS == "" || meta.Arch == "" {
		t.Fatalf("expected repo/platform metadata, got %+v", meta)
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

func TestInstalledAgentCommand(t *testing.T) {
	api := newTestAPI(t, nil, "agents")
	api.svc.Store.InstallLocal()
	meta := api.Meta()
	if meta.InstallWarning != "" || filepath.Dir(meta.Command) != filepath.Join(meta.DataHome, "bin") {
		t.Fatalf("local installation: %q, %q", meta.Command, meta.InstallWarning)
	}
	agentDir := t.TempDir()
	t.Setenv("HOME", agentDir)
	t.Setenv("USERPROFILE", agentDir)
	t.Setenv("WORKBUDDY_CONFIG_DIR", agentDir)
	file := filepath.Join(agentDir, "mcp.json")
	results, err := api.ImportAgents([]string{"WorkBuddy"}, "all")
	if err != nil || len(results) != 1 || results[0].File != file || !results[0].OK {
		t.Fatalf("import failed: %+v %v", results, err)
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{meta.ConfigSnippet, string(raw)} {
		var cfg struct {
			Servers map[string]core.ServerSpec `json:"mcpServers"`
		}
		if err := json.Unmarshal([]byte(text), &cfg); err != nil {
			t.Fatal(err)
		}
		spec := cfg.Servers["sjtu"]
		if spec.Command != meta.Command || !slices.Equal(spec.Args, []string{"mcp"}) {
			t.Fatalf("inconsistent config: %s", text)
		}
	}
	results, err = api.ImportAgents([]string{"WorkBuddy"}, "public")
	if err != nil || len(results) != 1 || !results[0].OK || results[0].Result != "已更新" || !strings.Contains(results[0].Notice, "手动启用") {
		t.Fatal(results, err)
	}
	var saved struct {
		Servers map[string]core.ServerSpec `json:"mcpServers"`
	}
	data, err := os.ReadFile(file)
	if err != nil || json.Unmarshal(data, &saved) != nil || saved.Servers["sjtu"].Command != meta.Command ||
		!slices.Equal(saved.Servers["sjtu"].Args, []string{"mcp", "--services", "public"}) {
		t.Fatalf("updated config: %s %v", data, err)
	}
	raw = []byte(`{"mcpServers":{"sjtu":{"command":"other","args":["mcp"]}}}`)
	if err := os.WriteFile(file, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	results, err = api.ImportAgents([]string{"WorkBuddy"}, "public")
	if err != nil || len(results) != 1 || results[0].OK || !strings.Contains(results[0].Notice, "新范围未生效") {
		t.Fatal(results, err)
	}
	if saved, err := os.ReadFile(file); err != nil || string(saved) != string(raw) {
		t.Fatal("overwrote conflicting server configuration", err)
	}
}

func TestDelaScopeChangeOnlyUpdatesSelectedClient(t *testing.T) {
	api := newTestAPI(t, nil, "agents")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("WORKBUDDY_CONFIG_DIR", home)
	if results, err := api.ImportAgents([]string{"Dela", "WorkBuddy"}, "share"); err != nil || len(results) != 2 || !results[0].OK || !results[1].OK {
		t.Fatal(results, err)
	}
	results, err := api.ImportAgents([]string{"Dela"}, "guides")
	if err != nil || len(results) != 1 || !results[0].OK || results[0].Result != "已更新" || results[0].Notice != "" {
		t.Fatal(results, err)
	}
	for file, want := range map[string]string{filepath.Join(home, ".dela", "mcp.json"): "guides", filepath.Join(home, "mcp.json"): "share"} {
		var cfg struct {
			Servers map[string]core.ServerSpec `json:"mcpServers"`
		}
		raw, err := os.ReadFile(file)
		if err != nil || json.Unmarshal(raw, &cfg) != nil || cfg.Servers["sjtu"].Command != api.Meta().Command ||
			!slices.Equal(cfg.Servers["sjtu"].Args, []string{"mcp", "--services", want}) {
			t.Fatalf("expected scope %s: %s %v", want, raw, err)
		}
	}
}

func TestScopedAgentImport(t *testing.T) {
	api := newTestAPI(t, nil, "agents")
	for _, scope := range []string{"public", "teaching,canvas,jcourse,shuiyuan,mail,activity,share,wj,pan,jwb", "jwc,dining,canvas", "directory"} {
		dir := t.TempDir()
		t.Setenv("WORKBUDDY_CONFIG_DIR", dir)
		file := filepath.Join(dir, "mcp.json")
		for _, invalid := range []string{"", "custom", ",", "jwc,unknown", "jwc,jwc", "all,mail"} {
			if results, err := api.ImportAgents([]string{"WorkBuddy"}, invalid); results != nil || !core.IsFailureCode(err, core.ErrUsage) {
				t.Fatal(invalid, results, err)
			}
		}
		api.svc.Store.UpdateBlocked = true
		if _, err := api.ImportAgents([]string{"WorkBuddy"}, scope); !core.IsFailureCode(err, core.ErrStorage) || !api.Meta().UpdateBlocked {
			t.Fatal("update block not honored", err)
		}
		if _, err := os.Stat(file); !os.IsNotExist(err) {
			t.Fatal("unexpected config file", err)
		}
		api.svc.Store.UpdateBlocked = false
		results, err := api.ImportAgents([]string{"WorkBuddy"}, scope)
		if err != nil || len(results) != 1 || results[0].File != file || !results[0].OK {
			t.Fatal(scope, results, err)
		}
		var cfg struct {
			Servers map[string]core.ServerSpec `json:"mcpServers"`
		}
		raw, err := os.ReadFile(file)
		if err != nil || json.Unmarshal(raw, &cfg) != nil || cfg.Servers["sjtu"].Command != api.Meta().Command ||
			!slices.Equal(cfg.Servers["sjtu"].Args, []string{"mcp", "--services", scope}) {
			t.Fatalf("inconsistent config: %s %v", raw, err)
		}
	}
}

func TestServiceToolsMatchMCP(t *testing.T) {
	api := newTestAPI(t, nil, "services")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	st, ct := mcp.NewInMemoryTransports()
	server, err := mcpserver.NewServer(api.svc, nil).Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	client, err := mcp.NewClient(&mcp.Implementation{Name: "gui-test", Version: "1"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	registered := make(map[string]string)
	for tool, err := range client.Tools(ctx, nil) {
		if err != nil {
			t.Fatal(err)
		}
		registered[tool.Name] = tool.Description
	}
	meta := api.Meta()
	for _, service := range meta.PublicServices {
		if service.Group == "" {
			t.Errorf("missing category for %s", service.ID)
		}
		if _, ok := core.ParseService(string(service.ID)); ok {
			t.Errorf("public service %s must not require account setup", service.ID)
		}
	}
	for _, service := range append(slices.Concat(meta.Services, meta.PublicServices), meta.DirectoryService) {
		if len(service.Tools) == 0 {
			t.Errorf("%s has no tools", service.ID)
		}
		for _, tool := range service.Tools {
			if registered[tool.Name] == "" || tool.Description == "" {
				t.Errorf("%s: unknown, duplicate, or undescribed tool %q", service.ID, tool.Name)
			}
			if service.ID == core.ServiceTeaching {
				for i, role := range tool.Roles {
					if !core.ValidTeachingRole(role) || slices.Contains(tool.Roles[:i], role) {
						t.Errorf("invalid or repeated role for %s: %v", tool.Name, tool.Roles)
					}
				}
				if len(tool.Roles) == 0 || tool.StudentOnly == slices.Contains(tool.Roles, core.RoleTeacher) ||
					!strings.Contains(registered[tool.Name], core.TeachingRoleLabel(tool.Roles)) {
					t.Errorf("inconsistent teaching roles for %s: %v", tool.Name, tool.Roles)
				}
			} else if len(tool.Roles) != 0 {
				t.Errorf("unexpected teaching roles for %s", tool.Name)
			}
			delete(registered, tool.Name)
		}
	}
	for name := range registered {
		t.Errorf("missing MCP tool in GUI: %s", name)
	}
}

func TestZoomLevels(t *testing.T) {
	api := newTestAPI(t, nil, "settings")
	ctx := context.Background()
	meta := api.Meta()
	if meta.DefaultZoom != 1.25 || api.GetZoom(ctx) != meta.DefaultZoom {
		t.Fatalf("expected default zoom 125%%, got %v / %v", meta.DefaultZoom, api.GetZoom(ctx))
	}
	if !slices.Equal(meta.ZoomLevels, []float64{1, 1.1, 1.15, 1.2, 1.25, 1.5}) {
		t.Fatalf("unexpected zoom levels: %v", meta.ZoomLevels)
	}
	for _, level := range meta.ZoomLevels {
		if got := api.SetZoom(ctx, level); got != level {
			t.Errorf("SetZoom(%v) = %v", level, got)
		}
	}
	for _, tc := range []struct{ input, want float64 }{
		{0.9, 1}, {1.16, 1.15}, {2.5, 1.5}, {math.NaN(), 1.25}, {math.Inf(1), 1.25},
	} {
		if got := api.SetZoom(ctx, tc.input); got != tc.want {
			t.Errorf("SetZoom(%v) = %v, want %v", tc.input, got, tc.want)
		}
	}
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

	t.Run("manual download prefers setup on Windows only", func(t *testing.T) {
		const base = "https://sjtumcp.changyo.me/download/sjtumcp/"
		body := `{"version":"9.0.0","assets":{"` + platformKey + `":{"url":"` + base + `sjtu-mcp.exe"},"windows-amd64-setup":{"url":"` + base + `sjtu-mcp-setup.exe"}}}`
		api := newTestAPI(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
		}), "")
		want := base + "sjtu-mcp.exe"
		if platformKey == "windows-amd64" {
			want = base + "sjtu-mcp-setup.exe"
		}
		if got := api.CheckUpdate(context.Background()).DownloadURL; got != want {
			t.Fatalf("download = %q, want %q", got, want)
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
	if len(all) != 51 {
		t.Fatalf("expected 51 directory entries, got %d", len(all))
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
		"https://dela.changyo.me",
	}
	for _, site := range api.SearchDirectory("") {
		allowed = append(allowed, site.URL)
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
		"https://sjtu.wiki/navigation?next=other",
		"https://sjtu.wiki/navigation#other",
		"https://sjtu.wiki:443/navigation",
		"https://sjtu.wiki.evil.example/navigation",
		"https://share.dyweb.sjtu.cn/other",
		"https://survivesjtu.gitbook.io/",
		"https://86sjt-primo.hosted.exlibrisgroup.com.cn/primo-explore/search?vid=other",
	}
	for _, u := range blocked {
		if err := api.OpenExternal(u); err == nil {
			t.Fatalf("expected %s to be blocked", u)
		}
	}
	if len(opened) != len(allowed) {
		t.Fatal("blocked link reached browser")
	}
	if _, ok := isAllowedDownloadURL("https://sjtu.wiki/navigation"); ok {
		t.Fatal("directory site allowed as an update source")
	}
}

func TestAPILoginMethodScope(t *testing.T) {
	api := newTestAPI(t, roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid login reached the network")
		return nil, nil
	}), "services")
	for _, id := range []string{"teaching", "activity", "share", "wj", "pan"} {
		if _, err := api.LoginToken(t.Context(), id, "manual"); !core.IsFailureCode(err, core.ErrUsage) {
			t.Fatalf("%s accepted manual GUI input: %v", id, err)
		}
	}
	for _, id := range []string{"canvas", "jcourse", "mail", "shuiyuan", "https://example.org/"} {
		if _, err := api.LoginJAccount(t.Context(), id, ""); !core.IsFailureCode(err, core.ErrUsage) {
			t.Fatalf("%s accepted as jAccount service: %v", id, err)
		}
	}
	for _, tc := range []struct{ id, role string }{
		{"teaching", ""}, {"teaching", "guest"}, {"activity", "student"}, {"share", "teacher"}, {"wj", "teacher"}, {"pan", "teacher"},
	} {
		if _, err := api.LoginJAccount(t.Context(), tc.id, tc.role); !core.IsFailureCode(err, core.ErrUsage) {
			t.Fatalf("%s accepted role %q: %v", tc.id, tc.role, err)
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
	if code := m.Run(); code != 0 {
		os.Exit(code)
	}
	if os.Getenv("SJTU_MCP_LIVE_WEBVIEW") != "1" {
		return
	}
	if err := runLiveWebViewSmoke(); err != nil {
		fmt.Fprintf(os.Stderr, "live WebView GUI smoke failed: %v\n", err)
		os.Exit(1)
	}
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
	updateWindow := os.Getenv("SJTU_MCP_UPDATE_TEST") == "window"
	if updateWindow {
		store.HomeDir = os.Getenv("SJTU_MCP_HOME")
		store.InstallLocal()
	}
	api := NewAPI(services.NewClient(store), "services")
	defer api.stopUpdate()
	mygo.SetFrontend(sub)
	mygo.Bind(api)

	var (
		consoleErrors []string
		mu            sync.Mutex
		version       string
		serviceCards  int
		agentRows     int
		agentIconsOK  bool
		snippetHasMCP bool
		evalErr       error
	)

	captureDir := os.Getenv("SJTU_MCP_CAPTURE_DIR")
	mygo.App.WhenReady(func() {
		opts := mainWindowOptions()
		opts.Hidden = captureDir == ""
		opts.Page.Session = mygo.NewEphemeralSession()
		win := mygo.NewWindow(opts)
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
						version: document.querySelector('#about-version')?.textContent || '',
						serviceCards: document.querySelectorAll('#services-list .svc-row').length,
						agentRows: document.querySelectorAll('#agents-list .agent-row').length,
						agentIconsOK: [...document.querySelectorAll('#agents-list .agent-row')].every(row => {
							const icons = [...row.querySelectorAll('img.agent-icon')];
							return icons.filter(img => getComputedStyle(img).display !== 'none').length === 1 &&
								icons.every(img => img.complete && img.naturalWidth > 0 && img.alt === '');
						}),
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
						agentIconsOK, _ = m["agentIconsOK"].(bool)
						snippetHasMCP, _ = m["snippetHasMcp"].(bool)
					}
					if version != "" && serviceCards == len(services.AccountServices()) && agentRows >= 15 && agentIconsOK {
						break
					}
					time.Sleep(100 * time.Millisecond)
				}
				if !agentIconsOK {
					evalErr = fmt.Errorf("missing or broken client icons in %d agent rows", agentRows)
					return
				}
				scopeOK, err := win.Page().Eval(`(() => {
					const select = mode => document.querySelector('[data-scope="' + mode + '"]').click();
					const snippet = document.querySelector('#config-snippet');
					const args = () => JSON.parse(snippet.textContent).mcpServers.sjtu.args.join(' ');
					const copy = document.querySelector('#btn-copy-snippet');
					const write = document.querySelector('#btn-import-agents');
					const accounts = [...document.querySelectorAll('#scope-options .scope-group')]
						.find(group => group.querySelector('legend').textContent === '账号服务');
					const ids = [...accounts.querySelectorAll('input')].map(input => input.value).join(',');
					const onlyAccounts = () => args() === 'mcp --services ' + ids && snippet.dataset.scope === ids &&
						document.querySelector('#agent-scope button.on[aria-pressed="true"]')?.dataset.scope === 'accounts' &&
						document.querySelector('#scope-options').hidden && !copy.disabled;
					const scopeNote = () => document.querySelector('#scope-note').textContent;
					if (!onlyAccounts() || !['账号','花积分','发布问卷'].every(text => scopeNote().includes(text))) return false;
					const toggle = document.querySelector('#btn-toggle-snippet');
					const expanded = () => document.querySelector('#code-snippet-wrap').classList.contains('open');
					if (expanded() || toggle.getAttribute('aria-expanded') !== 'false') return false;
					toggle.click();
					if (!expanded() || toggle.getAttribute('aria-expanded') !== 'true') return false;
					toggle.click();
					if (expanded() || !onlyAccounts()) return false;
					select('all');
					if (args() !== 'mcp' || snippet.dataset.scope !== 'all') return false;
					const trae = ['Trae CN', 'Trae'].map(name => document.querySelector('input[data-agent="' + name + '"]'));
					const warning = document.querySelector('#trae-scope-note');
					if (trae.some(cb => !cb) || !warning) return false;
					const original = trae.map(cb => cb.checked);
					for (const cb of trae) if (cb.checked) cb.click();
					if (!warning.hidden) return false;
					for (const cb of trae) {
						cb.click();
						if (warning.hidden || !warning.textContent || args() !== 'mcp') return false;
						cb.click();
					}
					trae[0].click();
					select('public');
					if (scopeNote().includes('发布问卷') || scopeNote().includes('花积分')) return false;
					if (args() !== 'mcp --services public' || snippet.dataset.scope !== 'public' || copy.disabled) return false;
					// Both copy paths are stubbed. Never touch the user's clipboard.
					const n = document.querySelectorAll('textarea').length;
					Object.defineProperty(navigator, 'clipboard', {configurable: true, value: {
						writeText() { throw new Error('unavailable'); }
					}});
					document.execCommand = () => false;
					try {
						copy.click();
						if (!document.querySelector('#status-pill.err')?.textContent.includes('复制失败') ||
							document.querySelectorAll('textarea').length !== n) return false;
					} finally {
						delete navigator.clipboard;
						delete document.execCommand;
						document.querySelector('#status-pill').hidden = true;
					}
					select('custom');
					if (!warning.hidden) return false;
					trae.forEach((cb, i) => { if (cb.checked !== original[i]) cb.click(); });
					if (snippet.textContent || snippet.dataset.scope || !copy.disabled || !write.disabled) return false;
					for (const id of ['canvas','directory','jwc']) {
						document.querySelector('#scope-options input[value="' + id + '"]').click();
					}
					if (args() !== 'mcp --services jwc,directory,canvas' || snippet.dataset.scope !== 'jwc,directory,canvas' ||
						!document.querySelector('#scope-note').textContent.includes('账号') || copy.disabled) return false;
					select('public');
					if (args() !== 'mcp --services public' || !document.querySelector('#scope-options').hidden) return false;
					select('all');
					if (args() !== 'mcp' || snippet.dataset.scope !== 'all') return false;
					select('accounts');
					return onlyAccounts();
				})()`)
				if err != nil || scopeOK != true {
					evalErr = fmt.Errorf("unexpected Agent tool selection: ok=%v error=%v", scopeOK, err)
					return
				}
				settingsOK, err := win.Page().Eval(`!document.querySelector('#app-header .brand-ver') &&
					document.querySelectorAll('[data-pref-zoom]').length === 6 &&
					document.querySelector('[data-pref-zoom].on')?.textContent === '125%' &&
					document.querySelectorAll('[data-pref-accent]').length === 10 &&
					document.querySelectorAll('[data-set-tab]').length === 3 &&
					document.querySelectorAll('#settings-panel .external svg').length === 3`)
				if err != nil || settingsOK != true || win.Page().ZoomFactor() != defaultZoom {
					evalErr = fmt.Errorf("unexpected default settings: ok=%v, zoom=%v, error=%v", settingsOK, win.Page().ZoomFactor(), err)
					return
				}
				navOK, err := win.Page().Eval(`['#nav', '.sub-tabs'].every(selector => {
					const nav = document.querySelector(selector);
					const active = nav.querySelector('button.on[aria-selected="true"]');
					const other = nav.querySelector('button:not(.on)');
					const highlight = nav.querySelector('.thumb') || active;
					return getComputedStyle(active).fontWeight === getComputedStyle(other).fontWeight &&
						getComputedStyle(highlight).boxShadow !== 'none';
				})`)
				if err != nil || navOK != true {
					evalErr = fmt.Errorf("unexpected navigation highlight: ok=%v, error=%v", navOK, err)
					return
				}
				shortcutsOK, err := win.Page().Eval(`(() => {
					document.querySelector('[data-set-tab="shortcuts"]')?.click();
					const panel = document.querySelector('#settings-panel');
					const rows = panel?.querySelectorAll('.shortcut-row').length || 0;
					const kbds = panel?.querySelectorAll('kbd').length || 0;
					const editable = panel?.querySelectorAll('input, textarea, button').length || 0;
					document.querySelector('[data-set-tab="general"]')?.click();
					return rows >= 8 && kbds >= 10 && editable === 0;
				})()`)
				if err != nil || shortcutsOK != true {
					evalErr = fmt.Errorf("unexpected shortcuts tab: ok=%v, error=%v", shortcutsOK, err)
					return
				}
				loginOK, err := win.Page().Eval(`['teaching','activity','share','wj','pan','canvas','jcourse','jwb'].every(id => {
					const toggle = () => document.querySelector('[data-toggle-svc="' + id + '"]').click();
					toggle();
					const editor = document.querySelector('[data-editor="' + id + '"]');
					const button = editor.querySelector('[data-ed-action="login-jaccount"]');
					const token = editor.querySelector('input[type="password"]');
					if (id === 'jwb') {
						toggle();
						return !button && !token && !!editor.querySelector('[data-copy-tool="save_sjtu_jwb_draft"]');
					}
					const tools = editor.querySelector('.tool-list').closest('details');
					if (!tools || tools.open) return false;
					tools.querySelector('summary').click();
					if (!tools.open || !tools.querySelector('[data-copy-tool]')) return false;
					if (id === 'wj' && !editor.querySelector('.ed-callout.warn')?.textContent.includes('发布问卷')) return false;
					if (id === 'pan' && !editor.querySelector('.ed-callout.warn')?.textContent.includes('覆盖文件')) return false;
					const ok = ['canvas','jcourse'].includes(id)
						? !!token && !button
						: button?.dataset.id === id && button.textContent.includes('jAccount') && !token &&
							button.dataset.role === (id === 'teaching' ? 'student' : '') &&
							!!editor.querySelector('[data-teaching-role]') === (id === 'teaching');
					toggle();
					return ok;
				})`)
				if err != nil || loginOK != true {
					evalErr = fmt.Errorf("unexpected login controls: ok=%v, error=%v", loginOK, err)
					return
				}
				toolsOK, err := win.Page().Eval(`(() => {
					const toggle = () => document.querySelector('[data-toggle-svc="teaching"]').click();
					toggle();
					const list = document.querySelector('[data-editor="teaching"] .tool-list');
					const names = [...list.querySelectorAll('dt code')].map(el => el.textContent);
					const ok = names.length === 17 && names[0] === 'get_sjtu_timetable' &&
						names.includes('export_sjtu_timetable_calendar') &&
						names.includes('export_sjtu_exam_calendar') && names.includes('exam_schedule') &&
						names.includes('list_sjtu_free_periods') &&
						names.includes('gpa') && names.includes('teaching_progress') &&
						list.querySelector('dd')?.textContent.includes('课表') && !list.querySelector('button');
					const role = id => document.querySelector('[data-teaching-role="' + id + '"]');
					const selected = id => role(id)?.getAttribute('aria-pressed') === 'true';
					if (!selected('student') || role('student').textContent !== '本科生') return false;
					role('graduate').click();
					const graduate = document.querySelector('[data-editor="teaching"]');
					const graduateTools = [...graduate.querySelectorAll('[data-copy-tool]')].map(el => el.textContent);
					const graduateOK = selected('graduate') && !selected('student') && role('graduate').textContent === '研究生' &&
						graduateTools.length === 4 && ['get_sjtu_timetable', 'list_sjtu_free_periods', 'export_sjtu_timetable_calendar', 'exam_schedule'].every(name => graduateTools.includes(name)) &&
						graduate.querySelector('[data-ed-action="login-jaccount"]')?.dataset.role === 'graduate' &&
						graduate.querySelector('.ed-note').textContent.includes('研究生应用管理平台');
					role('teacher').click();
					const teacher = document.querySelector('[data-editor="teaching"]');
					const visible = [...teacher.querySelectorAll('[data-copy-tool]')].map(el => el.textContent);
					const teacherOK = selected('teacher') && !selected('student') &&
						visible.length === 11 && visible.includes('syllabi') && !visible.includes('grades') &&
						visible.includes('get_sjtu_timetable') && visible.includes('list_sjtu_free_periods') &&
						visible.includes('export_sjtu_timetable_calendar') && !visible.includes('exam_schedule') &&
						teacher.querySelector('.ed-note').textContent.includes('本人本科授课课表') &&
						teacher.querySelector('[data-ed-action="login-jaccount"][data-id="teaching"]')?.dataset.role === 'teacher';
					role('student').click();
					const restored = selected('student') &&
						document.querySelector('[data-ed-action="login-jaccount"][data-id="teaching"]')?.dataset.role === 'student' &&
						document.querySelectorAll('[data-editor="teaching"] [data-copy-tool]').length === 17;
					toggle();
					return ok && graduateOK && teacherOK && restored;
				})()`)
				if err != nil || toolsOK != true {
					evalErr = fmt.Errorf("unexpected teaching tool list: ok=%v, error=%v", toolsOK, err)
					return
				}
				publicOK, err := win.Page().Eval(`(() => {
					const group = document.querySelector('#public-services-list');
					const ids = [...group.querySelectorAll('[data-toggle-svc]')].map(el => el.dataset.toggleSvc);
					const news = ['get_sjtu_university_info', 'list_sjtu_news', 'read_sjtu_news'];
					return ids.includes('news') && ids.every(id => {
						const toggle = () => group.querySelector('[data-toggle-svc="' + id + '"]').click();
						toggle();
						const editor = group.querySelector('[data-editor="' + id + '"]');
						if (!editor) return false;
						const tools = [...editor.querySelectorAll('[data-copy-tool]')].map(el => el.dataset.copyTool);
						const ok = tools.length > 0 &&
							(id !== 'news' || (tools.length === news.length && news.every(name => tools.includes(name)))) &&
							(id !== 'jwc' || tools.includes('get_sjtu_class_times')) &&
							!editor.querySelector('form, input, button');
						toggle();
						return ok && !group.querySelector('.editor');
					});
				})()`)
				if err != nil || publicOK != true {
					evalErr = fmt.Errorf("unexpected public service controls: ok=%v, error=%v", publicOK, err)
					return
				}
				searchOK, err := win.Page().Eval(`(() => {
					const field = document.querySelector('#tool-search');
					const hits = document.querySelector('#tool-search-results');
					const browse = document.querySelector('#services-browse');
					const search = value => {
						field.value = value;
						field.dispatchEvent(new Event('input', {bubbles: true}));
						return [...hits.querySelectorAll('[data-copy-tool]')].map(t => t.dataset.copyTool);
					};
					document.body.dispatchEvent(new KeyboardEvent('keydown', {key:'/', bubbles:true}));
					if (document.activeElement !== field) return false;
					document.querySelector('[data-toggle-svc="canvas"]').click();
					const draft = document.querySelector('#in-token-canvas');
					draft.value = 'draft-marker';
					draft.dispatchEvent(new Event('input', {bubbles:true}));
					const canvas = search('ＣＡＮＶＡＳ　截止');
					if (!browse.hidden || hits.hidden || hits.querySelector('form, input') || hits.innerHTML.includes('draft-marker') ||
						!canvas.includes('list_canvas_deadlines') || !canvas.includes('export_canvas_deadline_calendar') ||
						canvas.includes('list_canvas_files') || hits.querySelector('.tool-list-head')?.textContent !== 'Canvas · 需登录') return false;
					if (search('日历  课表').join() !== 'export_sjtu_timetable_calendar') return false;
					if (search('教务系统 研究生 考试').join() !== 'exam_schedule' ||
						!hits.querySelector('dd')?.textContent.includes('本科生、研究生')) return false;
					if (!search('教学信息服务网 教师 开课').includes('offerings')) return false;
					if (!search('教师课表').includes('get_sjtu_timetable')) return false;
					if (!search('Canvas 日历事件').includes('list_canvas_events')) return false;
					if (!search('巴士 时刻表').includes('get_sjtu_bus_timetable') || !search('校园卡').includes('list_sjtu_it_guides')) return false;
					if (search('校园网址').join() !== 'search_sjtu_services' || hits.querySelector('.tool-list-head')?.textContent !== '校园网址 · 无需登录') return false;
					if (search('draft-marker').length || !hits.querySelector('.empty-row')) return false;
					if (search('<img src=x>').length || hits.querySelector('img')) return false;
					field.dispatchEvent(new KeyboardEvent('keydown',{key:'Escape',bubbles:true,isComposing:true}));
					if (!field.value) return false;
					field.dispatchEvent(new KeyboardEvent('keydown',{key:'Escape',bubbles:true}));
					if (field.value || !hits.hidden || hits.childElementCount || browse.hidden || browse.querySelector('.editor')) return false;
					document.querySelector('[data-toggle-svc="canvas"]').click();
					const restored = document.querySelector('#in-token-canvas');
					const ok = restored.type === 'password' && restored.value === 'draft-marker';
					restored.value = '';
					restored.dispatchEvent(new Event('input', {bubbles:true}));
					document.querySelector('[data-toggle-svc="canvas"]').click();
					return ok;
				})()`)
				if err != nil || searchOK != true {
					evalErr = fmt.Errorf("unexpected tool search: ok=%v, error=%v", searchOK, err)
					return
				}
				_, err = win.Page().Eval(`document.querySelector('#nav button[data-tab="directory"]').click()`)
				if err != nil {
					evalErr = err
					return
				}
				for _, step := range []struct{ query, condition string }{
					{"", `document.querySelectorAll('#directory-list .section-head').length===7 && document.querySelectorAll('#directory-list button').length===51`},
					{"交大问卷", `document.querySelector('#directory-list button')?.dataset.openUrl==='https://wj.sjtu.edu.cn/questionnaire/list'`},
					{"学生社区 传承", `document.querySelectorAll('#directory-list .section-head').length===1 && document.querySelector('#directory-list .label')?.textContent==='学生社区' && document.querySelectorAll('#directory-list button').length===1 && document.querySelector('#directory-list button')?.dataset.openUrl==='https://share.dyweb.sjtu.cn/'`},
					{"查书 交大邮箱", `!!document.querySelector('#directory-list .empty-row')`},
				} {
					if step.query != "" {
						_, err = win.Page().Eval(fmt.Sprintf(`(() => {
							const field=document.querySelector('#directory-search');
							field.value=%q;
							field.dispatchEvent(new Event("input"));
						})()`, step.query))
						if err != nil {
							evalErr = err
							return
						}
					}
					timeout := time.Now().Add(3 * time.Second)
					for {
						ok, err := win.Page().Eval(step.condition)
						if err != nil || time.Now().After(timeout) {
							evalErr = fmt.Errorf("directory search %q failed: %v", step.query, err)
							return
						}
						if ok == true {
							break
						}
						time.Sleep(40 * time.Millisecond)
					}
				}
				if _, err := win.Page().Eval(`document.querySelector('#btn-clear-search').click();document.querySelector('#nav button[data-tab="services"]').click()`); err != nil {
					evalErr = err
					return
				}
				if err := checkTitleBar(win, opts); err != nil {
					evalErr = err
					return
				}
				if updateWindow {
					timeout := time.Now().Add(10 * time.Second)
					for {
						ready, err := win.Page().Eval(`!!document.querySelector('[data-set-action="restart-updated"]')`)
						if err != nil || time.Now().After(timeout) {
							evalErr = fmt.Errorf("automatic startup update did not reach restart: %v", err)
							return
						}
						if ready == true {
							break
						}
						time.Sleep(50 * time.Millisecond)
					}
					ok, err := win.Page().Eval(`(() => {
						document.querySelector('#nav button[data-tab="settings"]').click();
						const enabled = value => document.querySelector('[data-auto-update="' + value + '"]');
						if (enabled(true)?.getAttribute('aria-pressed') !== 'true') return false;
						enabled(false).click();
						return enabled(false).getAttribute('aria-pressed') === 'true' &&
							localStorage.getItem('sjtu-mcp:auto-update') === 'false' &&
							document.querySelector('.update-hint').textContent.includes('1.0.1') &&
							!document.querySelector('[data-set-action="install-update"]');
					})()`)
					if err != nil || ok != true {
						evalErr = fmt.Errorf("update controls: result=%v error=%v", ok, err)
						return
					}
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
					capture("01-settings-light.png", `document.documentElement.dataset.theme='light'; document.querySelector('#nav button[data-tab="settings"]')?.click(); document.querySelector('[data-set-tab="general"]')?.click(); document.querySelector('#view-settings').scrollTop = 0; setTimeout(() => document.querySelector('[data-set-action="check-update"]')?.click(), 60);`)
					capture("01b-settings-general-bottom.png", `document.querySelector('#view-settings').scrollTop = 9999;`)
					capture("01c-settings-shortcuts-light.png", `document.querySelector('[data-set-tab="shortcuts"]')?.click(); document.querySelector('#view-settings').scrollTop = 0;`)
					capture("02-settings-dark-crimson.png", `document.documentElement.dataset.theme='dark'; document.querySelector('[data-set-tab="general"]')?.click(); document.querySelector('#view-settings').scrollTop = 0; setTimeout(() => document.querySelector('[data-pref-accent="crimson"]')?.click(), 40);`)
					capture("02b-settings-dark-ack.png", `document.querySelector('#view-settings').scrollTop = 9999;`)
					capture("03-settings-diagnostics.png", `document.documentElement.dataset.theme='light'; document.querySelector('#view-settings').scrollTop = 0; document.querySelector('[data-pref-accent="graphite"]')?.click(); document.querySelector('[data-set-tab="diagnostics"]')?.click();`)
					capture("05-directory.png", `document.querySelector('#nav button[data-tab="directory"]')?.click();`)
					capture("06-agents.png", `document.querySelector('#nav button[data-tab="agents"]')?.click();`)
					capture("04-services-blue.png", `document.querySelector('#nav button[data-tab="services"]')?.click(); setTimeout(() => document.querySelector('[data-svc-row="canvas"]')?.click(), 60);`)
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
	if !strings.Contains(version, core.Version) || serviceCards != len(services.AccountServices()) || agentRows < 15 || !snippetHasMCP {
		return fmt.Errorf("unexpected GUI hydration: version=%q serviceCards=%d agentRows=%d snippetHasMCP=%v",
			version, serviceCards, agentRows, snippetHasMCP)
	}
	fmt.Printf("LIVE WEBVIEW SMOKE OK: version=%s serviceCards=%d agentRows=%d snippetHasMCP=%v consoleErrors=0\n",
		version, serviceCards, agentRows, snippetHasMCP)
	return nil
}

// Exercise the real MyGO insets, including their conversion to CSS pixels at high zoom.
func checkTitleBar(win *mygo.Window, opts mygo.WindowOptions) error {
	if runtime.GOOS == "windows" {
		work := mygo.Screen.PrimaryDisplay().WorkArea
		b := win.Bounds()
		if b.X < work.X || b.Y < work.Y || b.X+b.Width > work.X+work.Width || b.Y+b.Height > work.Y+work.Height {
			return fmt.Errorf("initial window %+v outside work area %+v", b, work)
		}
		if !win.IsMinimizable() {
			return errors.New("main window cannot be minimized")
		}
	}
	defer win.SetSize(opts.Width, opts.Height)
	defer win.Page().SetZoomFactor(opts.Page.ZoomFactor)
	for _, width := range []int{opts.Width, opts.MinWidth} {
		win.SetSize(width, opts.Height)
		for _, zoom := range zoomLevels {
			win.Page().SetZoomFactor(zoom)
			script := fmt.Sprintf(`(() => {
				const bar = document.querySelector('#app-header');
				const style = getComputedStyle(bar);
				const region = el => getComputedStyle(el).getPropertyValue('--app-region').trim();
				const inset = key => parseFloat(style.getPropertyValue('--mygo-titlebar-' + key));
				const left = inset('inset-left'), right = inset('inset-right');
				const height = inset('height');
				const brand = bar.querySelector('.brand').getBoundingClientRect();
				const nav = bar.querySelector('.seg').getBoundingClientRect();
				const actions = bar.querySelector('.top-actions').getBoundingClientRect();
				const ready = innerWidth <= %d / %f + 2 && Number.isFinite(height) &&
					(!%t || (right > 0 && Math.abs(height * %f - %d) < 1));
				const fits = brand.left >= left && brand.right <= nav.left && nav.right <= actions.left &&
					actions.right <= innerWidth - right + 0.5 && bar.offsetHeight + 1 >= height;
				return ready && fits && region(bar) === 'drag' &&
					[...bar.querySelectorAll('button')].every(b => region(b) === 'no-drag') ||
					JSON.stringify({innerWidth, left, right, height, brand, nav, actions});
			})()`, width, zoom, runtime.GOOS == "windows", zoom, opts.TitleBarHeight)
			deadline := time.Now().Add(2 * time.Second)
			for {
				result, err := win.Page().Eval(script)
				if err != nil {
					return err
				}
				if result == true {
					break
				}
				if time.Now().After(deadline) {
					return fmt.Errorf("title bar at width %d, zoom %g: %v", width, zoom, result)
				}
				time.Sleep(25 * time.Millisecond)
			}
		}
	}
	return nil
}
