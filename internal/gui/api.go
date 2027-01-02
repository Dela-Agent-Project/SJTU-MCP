package gui

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"golang.org/x/mod/semver"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/agents"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/directory"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shuiyuan"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/webview"
)

const (
	// RepoURL points to the public source repository.
	RepoURL = "https://github.com/Dela-Agent-Project/SJTU-MCP"
	// WebsiteURL points to the official sjtu-mcp website hosted on Cloudflare Workers.
	WebsiteURL = "https://sjtumcp.changyo.me"
	// DelaURL points to the official Dela website featured in Acknowledgements.
	DelaURL = "https://dela.changyo.me"
	// UpdateManifestURL points to the latest release manifest stored in Cloudflare R2.
	UpdateManifestURL = "https://sjtumcp.changyo.me/download/sjtumcp/latest.json"
)

var updateManifestURL = UpdateManifestURL

type releaseAsset struct {
	File   string `json:"file"`
	URL    string `json:"url"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

type releaseManifest struct {
	Version     string                  `json:"version"`
	Tag         string                  `json:"tag"`
	PublishedAt string                  `json:"publishedAt"`
	Notes       string                  `json:"notes"`
	Assets      map[string]releaseAsset `json:"assets"`
}

// UpdateInfo reports the result of checking for application updates.
type UpdateInfo struct {
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion,omitempty"`
	Available      bool   `json:"available"`
	CanInstall     bool   `json:"canInstall"`
	Installed      bool   `json:"installed"`
	Configured     bool   `json:"configured"`
	DownloadURL    string `json:"downloadUrl,omitempty"`
	Message        string `json:"message"`
}

// LoginProgressEvent streams progress for the active jAccount login.
type LoginProgressEvent struct {
	Image    string `json:"image,omitempty"`
	Service  string `json:"service"`
	Message  string `json:"message"`
	Checking bool   `json:"checking"`
}

var loginProgressEvent = mygo.NewEvent[LoginProgressEvent]("sjtu:login-progress")

const defaultZoom = 1.25

var zoomLevels = []float64{1, 1.1, 1.15, 1.2, defaultZoom, 1.5}

// AppMeta contains static metadata and config snippet for initial GUI hydration.
type AppMeta struct {
	Name             string               `json:"name"`
	Version          string               `json:"version"`
	OS               string               `json:"os"`
	Arch             string               `json:"arch"`
	RepoURL          string               `json:"repoUrl"`
	WebsiteURL       string               `json:"websiteUrl"`
	DelaURL          string               `json:"delaUrl"`
	InitialTab       string               `json:"initialTab"`
	DefaultZoom      float64              `json:"defaultZoom"`
	ZoomLevels       []float64            `json:"zoomLevels"`
	Command          string               `json:"command"`
	Args             []string             `json:"args"`
	ConfigSnippet    string               `json:"configSnippet"`
	InstallWarning   string               `json:"installWarning,omitempty"`
	UpdateBlocked    bool                 `json:"updateBlocked"`
	AutoUpdate       bool                 `json:"autoUpdate"`
	DataHome         string               `json:"dataHome"`
	Services         []shared.ServiceMeta `json:"services"`
	PublicServices   []shared.ServiceMeta `json:"publicServices"`
	DirectoryService shared.ServiceMeta   `json:"directoryService"`
}

// ShuiyuanStartResult returns the freshly generated one-time authorization URL.
type ShuiyuanStartResult struct {
	AuthURL string `json:"authUrl"`
}

// ImportOutcome reports the non-destructive import result for one Agent client.
type ImportOutcome struct {
	Name   string `json:"name"`
	File   string `json:"file"`
	Result string `json:"result"`
	OK     bool   `json:"ok"`
	Notice string `json:"notice,omitempty"`
}

// API exposes Go backend capabilities to the embedded MyGO frontend via mygo.Bind.
type API struct {
	svc        *services.Client
	initialTab string

	mu            sync.Mutex
	shuiyuanState *shuiyuan.ShuiyuanChallenge

	autoUpdate bool
	updateMu   sync.Mutex
	pending    *mygo.Update
	installed  string
	updateCtx  context.Context
	stop       context.CancelFunc
}

func NewAPI(svc *services.Client, initialTab string) *API {
	if initialTab == "" {
		initialTab = "services"
	}
	ctx, cancel := context.WithCancel(context.Background())
	auto := false
	if mygo.Updater.Enabled() {
		_, auto = svc.Store.InstalledGUI()
	}
	return &API{svc: svc, initialTab: initialTab, autoUpdate: auto, updateCtx: ctx, stop: cancel}
}

func (a *API) Meta() AppMeta {
	spec := a.svc.Store.ServerCommand()
	cfg := map[string]any{
		"mcpServers": map[string]any{
			"sjtu": spec,
		},
	}
	pretty, _ := json.MarshalIndent(cfg, "", "  ")
	if spec.Command == "" {
		pretty = nil
	}
	dataHome, _ := a.svc.Store.DataHome()
	return AppMeta{
		Name:             core.DisplayName,
		Version:          core.Version,
		OS:               runtime.GOOS,
		Arch:             runtime.GOARCH,
		RepoURL:          RepoURL,
		WebsiteURL:       WebsiteURL,
		DelaURL:          DelaURL,
		InitialTab:       a.initialTab,
		DefaultZoom:      defaultZoom,
		ZoomLevels:       zoomLevels,
		Command:          spec.Command,
		Args:             spec.Args,
		ConfigSnippet:    string(pretty),
		InstallWarning:   a.svc.Store.InstallWarning,
		UpdateBlocked:    a.svc.Store.UpdateBlocked,
		AutoUpdate:       a.autoUpdate,
		DataHome:         dataHome,
		PublicServices:   services.PublicServices(),
		DirectoryService: services.DirectoryService(),
		Services:         services.AccountServices(),
	}
}

func (a *API) CheckAll(ctx context.Context) services.StatusSummary {
	return a.svc.CheckAllServices(ctx)
}

func (a *API) CheckOne(ctx context.Context, service string) (services.ServiceState, error) {
	id, ok := core.ParseService(service)
	if !ok {
		return services.ServiceState{}, core.NewFailure(core.ErrUsage)
	}
	return a.svc.CheckService(ctx, id), nil
}

func (a *API) LoginJAccount(ctx context.Context, service, role string) (services.ServiceState, error) {
	id, ok := core.ParseService(service)
	if ok && role == "qr" && (id == core.ServicePan || id == core.ServiceCanvas) {
		caller := mygo.CallerWindow(ctx)
		if caller == nil {
			return services.ServiceState{}, core.NewFailure(core.ErrUsage)
		}
		err := a.svc.QRLogin(ctx, id, false, func(path string) {
			data, e := os.ReadFile(path)
			if e != nil {
				return
			}
			_ = loginProgressEvent.Emit(caller, LoginProgressEvent{Service: service, Message: "请在交我办扫码确认。请勿分享二维码。", Image: base64.StdEncoding.EncodeToString(data)})
		})
		if err != nil {
			return services.ServiceState{}, core.SafeFailure(err)
		}
		return services.ServiceState{ID: id, State: "connected", Message: "已连接"}, nil
	}
	if !ok || !webview.SupportsJAccount(id) {
		return services.ServiceState{}, core.NewFailure(core.ErrUsage)
	}
	caller := mygo.CallerWindow(ctx)
	err := webview.LoginInApp(ctx, a.svc, id, role, func(msg string, checking bool) {
		if caller != nil {
			_ = loginProgressEvent.Emit(caller, LoginProgressEvent{
				Service:  string(id),
				Message:  msg,
				Checking: checking,
			})
		}
	})
	if err != nil {
		return services.ServiceState{}, core.SafeFailure(err)
	}
	return services.ServiceState{ID: id, Role: role, State: "connected", Message: "已连接"}, nil
}

func (a *API) LoginToken(ctx context.Context, service, token string) (services.ServiceState, error) {
	id, ok := core.ParseService(service)
	if !ok || !id.UsesToken() || webview.SupportsJAccount(id) {
		return services.ServiceState{}, core.NewFailure(core.ErrUsage)
	}
	if err := a.svc.LoginToken(ctx, id, token); err != nil {
		return services.ServiceState{}, core.SafeFailure(err)
	}
	return services.ServiceState{ID: id, State: "connected", Message: "已连接"}, nil
}

func (a *API) StartShuiyuanAuth() (ShuiyuanStartResult, error) {
	ch, err := shuiyuan.NewShuiyuanAuthorization()
	if err != nil {
		return ShuiyuanStartResult{}, core.SafeFailure(err)
	}
	a.mu.Lock()
	a.shuiyuanState = ch
	a.mu.Unlock()
	go func(target string) { _ = mygo.Shell.OpenExternal(target) }(ch.URL)
	return ShuiyuanStartResult{AuthURL: ch.URL}, nil
}

func (a *API) CompleteShuiyuanAuth(ctx context.Context, ciphertext string) (services.ServiceState, error) {
	a.mu.Lock()
	ch := a.shuiyuanState
	a.mu.Unlock()
	if ch == nil {
		return services.ServiceState{}, core.NewFailure(core.ErrAuthorization)
	}
	if err := a.svc.LoginShuiyuan(ctx, ch, ciphertext); err != nil {
		return services.ServiceState{}, core.SafeFailure(err)
	}
	a.mu.Lock()
	if a.shuiyuanState == ch {
		a.shuiyuanState = nil
	}
	a.mu.Unlock()
	return services.ServiceState{ID: core.ServiceShuiyuan, State: "connected", Message: "已连接"}, nil
}

func (a *API) LoginMail(ctx context.Context, address, password string) (services.ServiceState, error) {
	if err := a.svc.LoginMail(ctx, address, password); err != nil {
		return services.ServiceState{}, core.SafeFailure(err)
	}
	return services.ServiceState{ID: core.ServiceMail, State: "connected", Message: "已连接"}, nil
}

func (a *API) Logout(ctx context.Context, service string, revoke bool) error {
	if revoke {
		if service != string(core.ServiceShuiyuan) {
			return core.NewFailure(core.ErrUsage)
		}
		if err := a.svc.RevokeAndLogoutShuiyuan(ctx); err != nil {
			return core.SafeFailure(err)
		}
		return nil
	}
	var target core.Service
	if service != "" {
		var ok bool
		target, ok = core.ParseService(service)
		if !ok {
			return core.NewFailure(core.ErrUsage)
		}
	}
	if err := a.svc.Store.Logout(ctx, target, ""); err != nil {
		return core.SafeFailure(err)
	}
	return nil
}

func (a *API) ListAgents() []agents.Target {
	return agents.DiscoverTargets("", nil)
}

func (a *API) ImportAgents(names []string, scope string) ([]ImportOutcome, error) {
	spec := a.svc.Store.ServerCommand()
	if scope != "all" {
		var err error
		spec, err = a.svc.ScopedServerCommand(scope)
		if err != nil {
			return nil, core.SafeFailure(err)
		}
	}
	targets := agents.DiscoverTargets("", nil)
	byName := make(map[string]agents.Target, len(targets))
	for _, t := range targets {
		byName[t.Name] = t
	}
	outcomes := make([]ImportOutcome, 0, len(names))
	for _, name := range names {
		t, ok := byName[name]
		if !ok {
			continue
		}
		res := "未找到本机程序，请重新启动"
		if spec.Command != "" {
			res = agents.ImportServer(t, spec)
		}
		isOK := res == "已导入" || res == "已更新" || res == "已存在"
		notice := ""
		if res == "同名，已保留" {
			notice = "新范围未生效。已保留自定义配置，请核对 sjtu 的程序路径和启动参数。"
		} else if res == "程序路径含空格，未写入" {
			notice = "请在 Trae 终端运行 sjtu-mcp --version。若能显示版本，可在「设置 → MCP」手动添加，将 command 改为 sjtu-mcp。"
		} else if isOK && t.Name == "WorkBuddy" {
			notice = "请在 WorkBuddy 的 MCP 设置中手动启用 sjtu"
		}
		outcomes = append(outcomes, ImportOutcome{
			Name:   t.Name,
			File:   t.File,
			Result: res,
			OK:     isOK,
			Notice: notice,
		})
	}
	return outcomes, nil
}

func (a *API) SearchDirectory(query string) []shared.DirectoryEntry {
	return directory.SearchDirectory(query)
}

func (a *API) RunDoctor() webview.DoctorReport {
	return webview.RunDoctor(a.svc.Store)
}

// SetWindowButtonsTheme keeps the Windows caption buttons legible when the
// desktop preference differs from the OS. Other windows keep their own theme.
func (a *API) SetWindowButtonsTheme(ctx context.Context, theme string) {
	if win := mygo.CallerWindow(ctx); win != nil {
		source := mygo.ThemeSource(theme)
		if source != mygo.ThemeLight && source != mygo.ThemeDark {
			source = mygo.ThemeSystem
		}
		win.SetWindowButtonsTheme(source)
	}
}

// SetZoom snaps saved preferences (including the old 90% option) to a supported level.
func (a *API) SetZoom(ctx context.Context, factor float64) float64 {
	zoom := defaultZoom
	if !math.IsNaN(factor) && !math.IsInf(factor, 0) {
		for _, level := range zoomLevels {
			if math.Abs(level-factor) < math.Abs(zoom-factor) {
				zoom = level
			}
		}
	}
	if win := mygo.CallerWindow(ctx); win != nil && win.Page() != nil {
		win.Page().SetZoomFactor(zoom)
	}
	return zoom
}

// GetZoom returns the current native WebView zoom factor.
func (a *API) GetZoom(ctx context.Context) float64 {
	if win := mygo.CallerWindow(ctx); win != nil && win.Page() != nil {
		if z := win.Page().ZoomFactor(); z > 0 {
			return math.Round(z*100) / 100
		}
	}
	return defaultZoom
}

func isAllowedExternalURL(rawURL string) (string, bool) {
	u, err := url.Parse(rawURL)
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Host == "" || u.User != nil {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	allowed := strings.HasSuffix(host, ".sjtu.edu.cn") ||
		host == "sjtu.edu.cn" ||
		host == "course.sjtu.plus" ||
		host == "github.com"
	if !allowed && WebsiteURL != "" {
		if wu, err := url.Parse(WebsiteURL); err == nil && strings.EqualFold(wu.Hostname(), host) {
			allowed = true
		}
	}
	if !allowed && DelaURL != "" {
		if du, err := url.Parse(DelaURL); err == nil && strings.EqualFold(du.Hostname(), host) {
			allowed = true
		}
	}
	// External catalogs and student sites only get their exact built-in link.
	if !allowed && !directory.IsDirectoryURL(rawURL) {
		return "", false
	}
	return u.String(), true
}

func isAllowedDownloadURL(rawURL string) (string, bool) {
	u, err := url.Parse(rawURL)
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Host == "" || u.User != nil {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	if host == "github.com" {
		return u.String(), true
	}
	if wu, err := url.Parse(WebsiteURL); err == nil && strings.EqualFold(wu.Hostname(), host) {
		return u.String(), true
	}
	return "", false
}

// Check the public download manifest when signed updates are unavailable.
func (a *API) checkDownload(ctx context.Context) UpdateInfo {
	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, updateManifestURL, nil)
	if err != nil {
		return UpdateInfo{
			CurrentVersion: core.Version,
			Configured:     true,
			Message:        "暂时无法连接更新源，请稍后重试。",
		}
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", core.AppName+"/"+core.Version)

	client := a.svc.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return UpdateInfo{
			CurrentVersion: core.Version,
			Configured:     true,
			Message:        "暂时无法连接更新源，请稍后重试。",
		}
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusNotFound {
		return UpdateInfo{
			CurrentVersion: core.Version,
			Configured:     true,
			Available:      false,
			Message:        "暂未发布正式安装包，当前版本 v" + core.Version,
		}
	}
	if resp.StatusCode != http.StatusOK {
		return UpdateInfo{
			CurrentVersion: core.Version,
			Configured:     true,
			Message:        "暂时无法连接更新源，请稍后重试。",
		}
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return UpdateInfo{
			CurrentVersion: core.Version,
			Configured:     true,
			Message:        "暂时无法连接更新源，请稍后重试。",
		}
	}
	var manifest releaseManifest
	if err := json.Unmarshal(raw, &manifest); err != nil || strings.TrimSpace(manifest.Version) == "" {
		return UpdateInfo{
			CurrentVersion: core.Version,
			Configured:     true,
			Message:        "暂时无法连接更新源，请稍后重试。",
		}
	}

	latest := strings.TrimPrefix(strings.TrimSpace(manifest.Version), "v")
	if semver.Compare("v"+latest, "v"+strings.TrimPrefix(core.Version, "v")) > 0 {
		dlURL := WebsiteURL
		platformKey := runtime.GOOS + "-" + runtime.GOARCH
		if _, ok := manifest.Assets[platformKey+"-setup"]; runtime.GOOS == "windows" && ok {
			platformKey += "-setup"
		}
		if asset, ok := manifest.Assets[platformKey]; ok {
			if safe, ok := isAllowedDownloadURL(asset.URL); ok {
				dlURL = safe
			}
		}
		return UpdateInfo{
			CurrentVersion: core.Version,
			LatestVersion:  latest,
			Available:      true,
			Configured:     true,
			DownloadURL:    dlURL,
			Message:        "发现新版本 v" + latest,
		}
	}

	return UpdateInfo{
		CurrentVersion: core.Version,
		LatestVersion:  latest,
		Available:      false,
		Configured:     true,
		Message:        "当前已是最新版本 (v" + core.Version + ")",
	}
}

// OpenWebsite opens the configured official website in the default browser.
func (a *API) OpenWebsite() error {
	if WebsiteURL == "" {
		return core.NewFailure(core.ErrUsage)
	}
	return a.OpenExternal(WebsiteURL)
}

var openExternalURL = mygo.Shell.OpenExternal

func (a *API) OpenExternal(rawURL string) error {
	safe, ok := isAllowedExternalURL(rawURL)
	if !ok {
		return core.NewFailure(core.ErrUsage)
	}
	return openExternalURL(safe)
}
