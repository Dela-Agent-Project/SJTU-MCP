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

func isAllowedSchoolNav(rawURL string) (allowed bool, upgraded string) {
	if rawURL == "" || rawURL == "about:blank" {
		return true, ""
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return false, ""
	}
	if strings.EqualFold(u.Scheme, "http") && strings.EqualFold(u.Host, "i.sjtu.edu.cn") && u.User == nil {
		u.Scheme = "https"
		return false, u.String()
	}
	origin := strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host)
	if strings.EqualFold(u.Scheme, "https") && (origin == core.TeachingOrigin || origin == core.JAccountOrigin) && u.User == nil {
		return true, ""
	}
	return false, ""
}

func isTeachingPortalLanding(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	origin := strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host)
	return origin == core.TeachingOrigin && u.User == nil && u.Path != "" &&
		u.Path != "/jaccountlogin" && u.Path != "/xtgl/login_slogin.html"
}

// LoginTeachingInApp opens an isolated ephemeral MyGO WebView window inside an already-running
// MyGO application, upgrades http://i.sjtu.edu.cn callbacks to HTTPS, captures HttpOnly cookies,
// validates access for the selected role, saves the encrypted session, and clears ephemeral WebView data.
func LoginTeachingInApp(ctx context.Context, svc *services.Client, role string, onStep func(message string, checking bool)) error {
	if !core.ValidTeachingRole(role) {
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

	rules, rulesErr := getHTTPSRules()
	// If content rules are unsupported on an older engine, OnWillNavigate still upgrades http://i.sjtu.edu.cn.
	if rulesErr != nil && !errors.Is(rulesErr, errors.ErrUnsupported) {
		return core.NewFailure(core.ErrWebView)
	}

	sess := mygo.NewEphemeralSession()
	pageOpts := mygo.PageOptions{
		Session:   sess,
		Untrusted: true,
	}
	if rules != nil {
		pageOpts.ContentRules = []*mygo.ContentRules{rules}
	}
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:  "登录上海交大教学信息服务网 · jAccount",
		Width:  980,
		Height: 720,
		Page:   pageOpts,
	})

	landedCh := make(chan struct{}, 1)
	closedCh := make(chan struct{}, 1)
	var doneOnce sync.Once
	markLanded := func() {
		doneOnce.Do(func() { landedCh <- struct{}{} })
	}

	win.OnClose(func(_ *mygo.CloseEvent) {
		select {
		case closedCh <- struct{}{}:
		default:
		}
	})
	win.Page().OnWillNavigate(func(e *mygo.NavigateEvent) {
		allowed, upgraded := isAllowedSchoolNav(e.URL)
		if upgraded != "" {
			e.PreventDefault()
			go func(target string) { _ = win.Page().LoadURL(target) }(upgraded)
			return
		}
		if !allowed {
			e.PreventDefault()
		}
	})
	win.Page().OnDidNavigate(func(u string) {
		if isTeachingPortalLanding(u) {
			markLanded()
		}
	})

	defer func() {
		_ = sess.ClearData(mygo.SiteDataAll)
		win.Destroy()
	}()

	report("请在弹出的学校独立窗口中完成 jAccount 认证，完成后将自动验证并关闭窗口。", false)
	if err := win.Page().LoadURL(core.LoginURL); err != nil {
		return core.NewFailure(core.ErrWebView)
	}

	select {
	case <-landedCh:
	case <-closedCh:
		return core.NewFailure(core.ErrCancelled)
	case <-loginCtx.Done():
		if errors.Is(loginCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
			return core.NewFailure(core.ErrTimeout)
		}
		return core.NewFailure(core.ErrCancelled)
	}

	if role == core.RoleTeacher {
		report("已返回教学信息服务网，正在验证教师登录状态…", true)
	} else {
		report("已返回教学信息服务网，正在验证学生课表访问权限…", true)
	}
	// Briefly wait for the final portal response cookies to settle in the native cookie store.
	time.Sleep(150 * time.Millisecond)

	cookies, err := sess.Cookies.List(mygo.CookieFilter{})
	if err != nil {
		return core.NewFailure(core.ErrWebView)
	}
	jar := FilterSchoolCookies(cookies, time.Now())
	jar.Role = role
	return svc.ConnectTeaching(loginCtx, jar)
}

// LoginTeachingStandalone boots a minimal MyGO event loop purely to show the ephemeral
// jAccount WebView login window from CLI mode (`sjtu-mcp login`), then exits cleanly.
func LoginTeachingStandalone(ctx context.Context, svc *services.Client, role string, onStep func(message string, checking bool)) error {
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
			loginErr = LoginTeachingInApp(runCtx, svc, role, onStep)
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
