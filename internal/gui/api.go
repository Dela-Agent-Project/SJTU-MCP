package gui

import (
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/agents"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/webview"
)

const (
	// RepoURL points to the public source repository.
	RepoURL = "https://github.com/Dela-Agent-Project/SJTU-MCP"
	// WebsiteURL points to the official sjtu-mcp website hosted on Cloudflare Workers.
	WebsiteURL = "https://sjtumcp.changyo.me"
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
	Configured     bool   `json:"configured"`
	DownloadURL    string `json:"downloadUrl,omitempty"`
	Message        string `json:"message"`
}

// LoginProgressEvent streams teaching WebView login updates to the frontend.
type LoginProgressEvent struct {
	Service  string `json:"service"`
	Message  string `json:"message"`
	Checking bool   `json:"checking"`
}

var loginProgressEvent = mygo.NewEvent[LoginProgressEvent]("sjtu:login-progress")

// CommandExample pairs a short label with a ready-to-copy CLI example.
type CommandExample struct {
	Label   string `json:"label"`
	Command string `json:"command"`
}

// ServiceMeta describes one campus service card and onboarding details for the GUI.
type ServiceMeta struct {
	ID       core.Service     `json:"id"`
	Name     string           `json:"name"`
	Tags     string           `json:"tags"`
	Summary  string           `json:"summary"`
	Examples []CommandExample `json:"examples"`
}

// AppMeta contains static metadata and config snippet for initial GUI hydration.
type AppMeta struct {
	Name          string        `json:"name"`
	Version       string        `json:"version"`
	OS            string        `json:"os"`
	Arch          string        `json:"arch"`
	RepoURL       string        `json:"repoUrl"`
	WebsiteURL    string        `json:"websiteUrl"`
	InitialTab    string        `json:"initialTab"`
	Command       string        `json:"command"`
	Args          []string      `json:"args"`
	ConfigSnippet string        `json:"configSnippet"`
	DataHome      string        `json:"dataHome"`
	Services      []ServiceMeta `json:"services"`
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
	shuiyuanState *services.ShuiyuanChallenge
}

func NewAPI(svc *services.Client, initialTab string) *API {
	if initialTab == "" {
		initialTab = "services"
	}
	return &API{svc: svc, initialTab: initialTab}
}

func (a *API) Meta() AppMeta {
	spec := core.ServerCommand()
	cfg := map[string]any{
		"mcpServers": map[string]any{
			"sjtu": spec,
		},
	}
	pretty, _ := json.MarshalIndent(cfg, "", "  ")
	dataHome, _ := a.svc.Store.DataHome()
	return AppMeta{
		Name:          core.AppName,
		Version:       core.Version,
		OS:            runtime.GOOS,
		Arch:          runtime.GOARCH,
		RepoURL:       RepoURL,
		WebsiteURL:    WebsiteURL,
		InitialTab:    a.initialTab,
		Command:       spec.Command,
		Args:          spec.Args,
		ConfigSnippet: string(pretty),
		DataHome:      dataHome,
		Services: []ServiceMeta{
			{
				ID:      core.ServiceTeaching,
				Name:    core.ServiceNames[core.ServiceTeaching],
				Tags:    "本科课表 · 教学周 · 实践课",
				Summary: "在独立原生 WebView 中完成 jAccount 登录，只读取本人本科课表，不触碰日常浏览器会话。",
				Examples: []CommandExample{
					{Label: "今日课表", Command: "sjtu-mcp timetable --today"},
					{Label: "明日课表", Command: "sjtu-mcp timetable --tomorrow"},
					{Label: "本周课表", Command: "sjtu-mcp timetable --week current"},
					{Label: "下周课表", Command: "sjtu-mcp timetable --week next"},
				},
			},
			{
				ID:      core.ServiceCanvas,
				Name:    core.ServiceNames[core.ServiceCanvas],
				Tags:    "课程 · 作业 · 公告 · 课件",
				Summary: "同步课程、作业截止时间、公告与课件链接，个人访问令牌加密保存在本机。",
				Examples: []CommandExample{
					{Label: "课程列表", Command: "sjtu-mcp canvas courses"},
					{Label: "作业清单", Command: "sjtu-mcp canvas assignments --course 123"},
					{Label: "课程公告", Command: "sjtu-mcp canvas announcements --course 123"},
					{Label: "课件文件", Command: "sjtu-mcp canvas files --course 123"},
				},
			},
			{
				ID:      core.ServiceJCourse,
				Name:    core.ServiceNames[core.ServiceJCourse],
				Tags:    "课程评分 · 教师 · 同学点评",
				Summary: "查询选课社区的课程评分分布、开课学期与同学评价，API Key 加密保存在本机。",
				Examples: []CommandExample{
					{Label: "搜索课程", Command: "sjtu-mcp jcourse courses --query 数学"},
					{Label: "课程详情", Command: "sjtu-mcp jcourse course --course 123"},
					{Label: "同学点评", Command: "sjtu-mcp jcourse reviews --course 123"},
					{Label: "搜索教师", Command: "sjtu-mcp jcourse teachers --query 张"},
				},
			},
			{
				ID:      core.ServiceShuiyuan,
				Name:    core.ServiceNames[core.ServiceShuiyuan],
				Tags:    "分类 · 主题 · 搜索 · 读帖",
				Summary: "仅申请只读访问权限，供 AI 助手检索与阅读公开主题；非官方客户端须先取得社区许可。",
				Examples: []CommandExample{
					{Label: "社区分类", Command: "sjtu-mcp shuiyuan categories"},
					{Label: "最新主题", Command: "sjtu-mcp shuiyuan topics"},
					{Label: "搜索帖子", Command: "sjtu-mcp shuiyuan search --query 图书馆"},
					{Label: "阅读楼层", Command: "sjtu-mcp shuiyuan topic --topic 123"},
				},
			},
			{
				ID:      core.ServiceMail,
				Name:    core.ServiceNames[core.ServiceMail],
				Tags:    "查信 · 读正文 · 下载附件",
				Summary: "通过加密只读 IMAP 在线查信、读信与下载附件，不改变已读状态，不建本地邮件库。",
				Examples: []CommandExample{
					{Label: "文件夹", Command: "sjtu-mcp mail folders"},
					{Label: "未读邮件", Command: "sjtu-mcp mail search --unread"},
					{Label: "阅读正文", Command: "sjtu-mcp mail read --id 123-0123456789abcdef"},
					{Label: "下载附件", Command: "sjtu-mcp mail download --id 123-0123456789abcdef --part 2"},
				},
			},
		},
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

func (a *API) LoginTeaching(ctx context.Context) (services.ServiceState, error) {
	caller := mygo.CallerWindow(ctx)
	err := webview.LoginTeachingInApp(ctx, a.svc, func(msg string, checking bool) {
		if caller != nil {
			_ = loginProgressEvent.Emit(caller, LoginProgressEvent{
				Service:  string(core.ServiceTeaching),
				Message:  msg,
				Checking: checking,
			})
		}
	})
	if err != nil {
		return services.ServiceState{}, core.SafeFailure(err)
	}
	return services.ServiceState{ID: core.ServiceTeaching, State: "connected", Message: "已连接"}, nil
}

func (a *API) LoginToken(ctx context.Context, service, token string) (services.ServiceState, error) {
	id, ok := core.ParseService(service)
	if !ok || (id != core.ServiceCanvas && id != core.ServiceJCourse) {
		return services.ServiceState{}, core.NewFailure(core.ErrUsage)
	}
	if err := a.svc.LoginToken(ctx, id, token); err != nil {
		return services.ServiceState{}, core.SafeFailure(err)
	}
	return services.ServiceState{ID: id, State: "connected", Message: "已连接"}, nil
}

func (a *API) StartShuiyuanAuth() (ShuiyuanStartResult, error) {
	ch, err := services.NewShuiyuanAuthorization()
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

func (a *API) ImportAgents(names []string) []ImportOutcome {
	targets := agents.DiscoverTargets("", nil)
	byName := make(map[string]agents.Target, len(targets))
	for _, t := range targets {
		byName[t.Name] = t
	}
	spec := core.ServerCommand()
	outcomes := make([]ImportOutcome, 0, len(names))
	for _, name := range names {
		t, ok := byName[name]
		if !ok {
			continue
		}
		res := agents.ImportServer(t, spec)
		isOK := res == "已导入" || res == "已存在"
		notice := ""
		if isOK && t.Name == "WorkBuddy" {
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
	return outcomes
}

func (a *API) SearchDirectory(query string) []services.DirectoryEntry {
	return services.SearchDirectory(query)
}

func (a *API) RunDoctor() webview.DoctorReport {
	return webview.RunDoctor(a.svc.Store)
}

// SetZoom applies a native WebView zoom factor clamped to [0.75, 1.5].
func (a *API) SetZoom(ctx context.Context, factor float64) float64 {
	if math.IsNaN(factor) || math.IsInf(factor, 0) {
		factor = 1
	}
	if factor < 0.75 {
		factor = 0.75
	}
	if factor > 1.5 {
		factor = 1.5
	}
	factor = math.Round(factor*100) / 100
	if win := mygo.CallerWindow(ctx); win != nil && win.Page() != nil {
		win.Page().SetZoomFactor(factor)
	}
	return factor
}

// GetZoom returns the current native WebView zoom factor.
func (a *API) GetZoom(ctx context.Context) float64 {
	if win := mygo.CallerWindow(ctx); win != nil && win.Page() != nil {
		if z := win.Page().ZoomFactor(); z > 0 {
			return math.Round(z*100) / 100
		}
	}
	return 1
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
	if !allowed {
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

func splitSemver(v string) (nums [3]int, pre string, ok bool) {
	s := strings.TrimPrefix(strings.TrimSpace(v), "v")
	if s == "" {
		return nums, "", false
	}
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		s = s[:idx]
	}
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		pre = s[idx+1:]
		s = s[:idx]
	}
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return nums, "", false
	}
	for i := range 3 {
		n, err := strconv.Atoi(parts[i])
		if err != nil || n < 0 {
			return nums, "", false
		}
		nums[i] = n
	}
	return nums, pre, true
}

// compareSemver compares two semantic versions, returning >0 if a > b, <0 if a < b, 0 if equal.
func compareSemver(a, b string) int {
	an, apre, aok := splitSemver(a)
	bn, bpre, bok := splitSemver(b)
	if !aok || !bok {
		return strings.Compare(strings.TrimPrefix(a, "v"), strings.TrimPrefix(b, "v"))
	}
	for i := range 3 {
		if an[i] != bn[i] {
			if an[i] > bn[i] {
				return 1
			}
			return -1
		}
	}
	if apre == bpre {
		return 0
	}
	if apre == "" {
		return 1
	}
	if bpre == "" {
		return -1
	}
	return strings.Compare(apre, bpre)
}

// CheckUpdate checks the R2 release manifest served through sjtumcp.changyo.me.
func (a *API) CheckUpdate(ctx context.Context) UpdateInfo {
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
	if compareSemver(latest, core.Version) > 0 {
		dlURL := WebsiteURL
		platformKey := runtime.GOOS + "-" + runtime.GOARCH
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
