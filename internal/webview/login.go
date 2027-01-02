package webview

import (
	"context"
	"errors"
	"net/url"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/egoist/mygo"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/activity"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/pan"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/share"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/wj"
)

const sjtuMakeHTTPSRules = `[
	{"trigger":{"url-filter":"^http://i\\.sjtu\\.edu\\.cn/"},"action":{"type":"make-https"}}
]`

var (
	rulesMu       sync.Mutex
	compiledRules *mygo.ContentRules
)

func getHTTPSRules() (*mygo.ContentRules, error) {
	rulesMu.Lock()
	defer rulesMu.Unlock()
	if compiledRules != nil {
		return compiledRules, nil
	}
	rules, err := mygo.CompileContentRules("sjtu-mcp-https-upgrade", sjtuMakeHTTPSRules)
	if err != nil {
		return nil, err
	}
	compiledRules = rules
	return compiledRules, nil
}

func loginOrigin(target core.Service, role string) string {
	switch target {
	case core.ServiceTeaching:
		if role == core.RoleGraduate {
			return core.GraduateOrigin
		}
		return core.TeachingOrigin
	case core.ServiceWJ:
		return wj.Origin
	case core.ServiceActivity:
		return activity.ActivityOrigin
	case core.ServiceShare:
		return share.ShareOrigin
	case core.ServicePan:
		return pan.Origin
	}
	return ""
}

// SupportsJAccount reports whether this service has a built-in login page.
func SupportsJAccount(target core.Service) bool {
	return loginOrigin(target, "") != ""
}

func httpsOrigin(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return ""
	}
	return "https://" + strings.ToLower(u.Host)
}

func isAllowedSchoolNav(site, rawURL string) (allowed bool, upgraded string) {
	if site == "" {
		return false, ""
	}
	if rawURL == "" || rawURL == "about:blank" {
		return true, ""
	}
	if site == core.TeachingOrigin {
		u, err := url.Parse(rawURL)
		if err == nil && u.Scheme == "http" && strings.EqualFold(u.Host, "i.sjtu.edu.cn") && u.User == nil {
			u.Scheme = "https"
			return false, u.String()
		}
	}
	origin := httpsOrigin(rawURL)
	if origin == site || origin == core.JAccountOrigin {
		return true, ""
	}
	if site == pan.Origin && origin == "https://jaccount-api.sjtu.edu.cn" {
		return true, ""
	}
	return false, ""
}

func panCallbackCode(rawURL string) string {
	if httpsOrigin(rawURL) != pan.Origin {
		return ""
	}
	u, err := url.Parse(rawURL)
	if err != nil || u.User != nil {
		return ""
	}
	return u.Query().Get("code")
}

func isTeachingPortalLanding(site, rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil || u.User != nil || !strings.EqualFold(u.Scheme+"://"+u.Host, site) {
		return false
	}
	if site == core.GraduateOrigin {
		return strings.HasPrefix(u.Path, "/gsapp/")
	}
	return site == core.TeachingOrigin && u.Path != "" &&
		u.Path != "/jaccountlogin" && u.Path != "/xtgl/login_slogin.html"
}

func allowSharePopup(opener string, req mygo.WindowOpenRequest) bool {
	return req.UserInitiated && httpsOrigin(opener) == share.ShareOrigin && httpsOrigin(req.URL) == core.JAccountOrigin
}

func restrictLoginWindow(win *mygo.Window, site, name string) {
	page := win.Page()
	page.OnWillNavigate(func(e *mygo.NavigateEvent) {
		allowed, upgraded := isAllowedSchoolNav(site, e.URL)
		if !allowed {
			e.PreventDefault()
		}
		if upgraded != "" {
			go func() { _ = page.LoadURL(upgraded) }()
		}
	})
	// WebViews have no address bar. Show the committed origin in the native
	// title, without any callback parameters or page-controlled title text.
	page.OnPageTitleUpdated(func(e *mygo.TitleEvent) { e.PreventDefault() })
	page.OnDidNavigate(func(raw string) {
		title := "登录" + name
		if origin := httpsOrigin(raw); origin != "" {
			title += " · " + origin
		}
		win.SetTitle(title)
	})
}

// LoginInApp lets the selected site complete its own jAccount flow. Every
// attempt gets a new, untrusted session, separate from the desktop UI.
func LoginInApp(ctx context.Context, svc *services.Client, target core.Service, role string, onStep func(message string, checking bool)) error {
	origin := loginOrigin(target, role)
	if target == core.ServiceTeaching {
		if !core.ValidTeachingRole(role) {
			return core.NewFailure(core.ErrUsage)
		}
	} else if origin == "" || role != "" {
		return core.NewFailure(core.ErrUsage)
	}
	if err := svc.Store.CheckDirectory(); err != nil {
		return err
	}
	if err := svc.Store.CheckKeychain(); err != nil {
		return err
	}
	loginCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()

	report := func(msg string, checking bool) {
		if onStep != nil {
			onStep(msg, checking)
		}
	}

	startURL := origin + "/"
	pageOpts := mygo.PageOptions{Untrusted: true}
	if origin == core.GraduateOrigin {
		startURL = core.GraduateLoginURL
	} else if target == core.ServiceTeaching {
		startURL = core.LoginURL
		// Older engines still get the OnWillNavigate upgrade below.
		rules, err := getHTTPSRules()
		if err != nil && !errors.Is(err, errors.ErrUnsupported) {
			return core.NewFailure(core.ErrWebView)
		}
		if rules != nil {
			pageOpts.ContentRules = []*mygo.ContentRules{rules}
		}
	} else if target == core.ServiceWJ {
		startURL = wj.ListURL
	} else if target == core.ServiceActivity {
		startURL = origin + "/auth"
	} else if target == core.ServicePan {
		startURL = pan.LoginURL
	}
	sess := mygo.NewEphemeralSession()
	pageOpts.Session = sess
	name := core.ServiceNames[target]
	if target == core.ServiceTeaching {
		name += "（" + core.TeachingRoleName(role) + "）"
	}
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:  "登录" + name + " · jAccount",
		Width:  980,
		Height: 720,
		Page:   pageOpts,
	})

	defer func() {
		_ = sess.ClearData(mygo.SiteDataAll)
		win.Destroy()
	}()
	win.OnClose(func(_ *mygo.CloseEvent) { cancel() })
	win.OnClosed(cancel)
	restrictLoginWindow(win, origin, name)
	landedCh := make(chan struct{}, 1)
	if target == core.ServiceTeaching {
		win.Page().OnDidNavigate(func(u string) {
			if isTeachingPortalLanding(origin, u) {
				select {
				case landedCh <- struct{}{}:
				default:
				}
			}
		})
	}
	if target == core.ServiceShare {
		// SHARE may use a same-session popup and return to its original tab
		// via BroadcastChannel. Keep the child under the same restrictions.
		off := mygo.App.OnWindowCreated(func(child *mygo.Window) {
			if child.Parent() == win {
				restrictLoginWindow(child, origin, name)
			}
		})
		defer off()
		win.Page().SetWindowOpenHandler(func(req mygo.WindowOpenRequest) *mygo.WindowOptions {
			if !allowSharePopup(win.Page().URL(), req) {
				return nil
			}
			return &mygo.WindowOptions{Parent: win, Title: "传承交大 · jAccount", Width: 880, Height: 720, Page: pageOpts}
		})
	}

	panCodeCh := make(chan string, 1)
	if target == core.ServicePan {
		sendCode := func(code string) {
			if code == "" {
				return
			}
			select {
			case panCodeCh <- code:
			default:
			}
		}
		// Prevent the SPA from consuming the one-time SSO code before Go exchanges it.
		win.Page().OnWillNavigate(func(e *mygo.NavigateEvent) {
			if code := panCallbackCode(e.URL); code != "" {
				e.PreventDefault()
				sendCode(code)
			}
		})
		win.Page().OnDidNavigate(func(u string) {
			if code := panCallbackCode(u); code != "" {
				sendCode(code)
			}
		})
	}

	report("请在独立窗口中使用 jAccount 登录"+name+"，验证成功后窗口会自动关闭。", false)
	if err := win.Page().LoadURL(startURL); err != nil {
		return core.NewFailure(core.ErrWebView)
	}

	if target == core.ServicePan {
		var code string
		select {
		case code = <-panCodeCh:
		case <-loginCtx.Done():
			return loginStopped(loginCtx)
		}
		report("正在验证交大云盘的访问权限…", true)
		err := svc.Pan().Connect(loginCtx, code)
		if err != nil && loginCtx.Err() != nil {
			return loginStopped(loginCtx)
		}
		return err
	}

	if target != core.ServiceTeaching {
		token, err := waitForSiteToken(loginCtx, target, win.Page(), sess)
		if err != nil {
			return err
		}
		report("正在验证"+name+"的访问权限…", true)
		err = svc.LoginToken(loginCtx, target, token)
		if err != nil && loginCtx.Err() != nil {
			return loginStopped(loginCtx)
		}
		return err
	}

	select {
	case <-landedCh:
	case <-loginCtx.Done():
		return loginStopped(loginCtx)
	}

	if role == core.RoleTeacher {
		report("已返回教学信息服务网，正在验证教师登录状态…", true)
	} else {
		report("正在验证"+core.TeachingRoleName(role)+"课表访问权限…", true)
	}
	// Briefly wait for the final portal response cookies to settle in the native cookie store.
	time.Sleep(150 * time.Millisecond)

	cookies, err := sess.Cookies.List(mygo.CookieFilter{})
	if err != nil {
		return core.NewFailure(core.ErrWebView)
	}
	jar := FilterSchoolCookies(cookies, time.Now(), role)
	return svc.Teaching().ConnectTeaching(loginCtx, jar)
}

func loginStopped(ctx context.Context) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return core.NewFailure(core.ErrTimeout)
	}
	return core.NewFailure(core.ErrCancelled)
}

// These sites finish the exchange asynchronously, after navigation. Read only
// the selected site's login result, never storage on the jAccount page.
func waitForSiteToken(ctx context.Context, target core.Service, page *mygo.Page, sess *mygo.Session) (string, error) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return "", loginStopped(ctx)
		case <-ticker.C:
		}
		origin := loginOrigin(target, "")
		if httpsOrigin(page.URL()) != origin {
			continue
		}
		switch target {
		case core.ServiceActivity, core.ServiceWJ:
			name := activityCookie
			if target == core.ServiceWJ {
				name = wjCookie
			}
			cookies, err := sess.Cookies.List(mygo.CookieFilter{
				URL: origin + "/", Name: name,
			})
			if err != nil {
				if ctx.Err() != nil {
					return "", loginStopped(ctx)
				}
				return "", core.NewFailure(core.ErrWebView)
			}
			if token := siteCookieToken(cookies, time.Now(), name, origin); token != "" {
				return token, nil
			}
		case core.ServiceShare:
			// Recheck the origin inside the document in case it navigated.
			value, err := page.EvalContext(ctx, `location.origin === "`+share.ShareOrigin+`" ? localStorage.getItem("token") : null`)
			if err != nil {
				// Navigation also cancels EvalContext. Retry on the new page.
				var jsErr *mygo.EvalError
				if errors.As(err, &jsErr) {
					return "", core.NewFailure(core.ErrWebView)
				}
				continue
			}
			if token, ok := value.(string); ok && token != "" {
				return token, nil
			}
		}
	}
}

// LoginStandalone boots a minimal MyGO event loop for CLI jAccount login.
func LoginStandalone(ctx context.Context, svc *services.Client, target core.Service, role string, onStep func(message string, checking bool)) error {
	if err := svc.Store.CheckDirectory(); err != nil {
		return err
	}
	if err := svc.Store.CheckKeychain(); err != nil {
		return err
	}
	runCtx, stopSig := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stopSig()

	var loginErr error
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.WhenReady(func() {
		go func() {
			defer mygo.App.Quit()
			loginErr = LoginInApp(runCtx, svc, target, role, onStep)
		}()
	})
	if err := mygo.App.Run(); err != nil {
		if loginErr != nil {
			return loginErr
		}
		return core.NewFailure(core.ErrWebView)
	}
	return loginErr
}

// DoctorCheck represents one diagnostic check result.
type DoctorCheck struct {
	Label   string `json:"label"`
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}

// DoctorReport aggregates environment diagnostic results.
type DoctorReport struct {
	OK     bool          `json:"ok"`
	Checks []DoctorCheck `json:"checks"`
}

// RunDoctor checks local directory permissions, OS keychain access, and native WebView platform info.
func RunDoctor(store *core.Store) DoctorReport {
	var checks []DoctorCheck
	add := func(label string, fn func() (string, error)) {
		msg, err := fn()
		if err != nil {
			checks = append(checks, DoctorCheck{Label: label, OK: false, Message: core.SafeFailure(err).Message})
			return
		}
		if msg == "" {
			msg = "可用"
		}
		checks = append(checks, DoctorCheck{Label: label, OK: true, Message: msg})
	}

	add("本地目录", func() (string, error) {
		if err := store.CheckDirectory(); err != nil {
			return "", err
		}
		home, err := store.DataHome()
		return home, err
	})
	add("系统钥匙串", func() (string, error) {
		if err := store.CheckKeychain(); err != nil {
			return "", err
		}
		switch runtime.GOOS {
		case "windows":
			return "Windows 凭据管理器可用", nil
		case "darwin":
			return "macOS 钥匙串可用", nil
		default:
			return "Secret Service 钥匙串可用", nil
		}
	})
	add("系统 WebView", func() (string, error) {
		switch runtime.GOOS {
		case "windows":
			return "MyGO 原生 WebView2（无需外部 Chrome/Playwright）", nil
		case "darwin":
			return "MyGO 原生 WKWebView", nil
		default:
			return "MyGO 原生 WebKitGTK", nil
		}
	})

	allOK := true
	for _, c := range checks {
		if !c.OK {
			allOK = false
			break
		}
	}
	return DoctorReport{OK: allOK, Checks: checks}
}
