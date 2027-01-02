package webview

import (
	"context"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/activity"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/pan"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/share"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/wj"
)

func TestFilterSchoolCookiesScopeAndExpiry(t *testing.T) {
	now := time.Now().UTC()
	future := now.Add(time.Hour)
	past := now.Add(-time.Hour)

	jar := FilterSchoolCookies([]mygo.Cookie{
		{Name: "sid", Value: "site", Domain: "i.sjtu.edu.cn", Path: "/", Secure: true, HTTPOnly: true},
		{Name: "sso", Value: "login", Domain: "jaccount.sjtu.edu.cn", Path: "/", Secure: true, HTTPOnly: true},
		{Name: "wide", Value: "school", Domain: ".sjtu.edu.cn", Path: "/", Secure: true, HTTPOnly: true, Expires: future},
		{Name: "other", Value: "x", Domain: "v.sjtu.edu.cn", Path: "/", Secure: true},
		{Name: "parent", Value: "x", Domain: ".edu.cn", Path: "/", Secure: true},
		{Name: "expired", Value: "x", Domain: "i.sjtu.edu.cn", Path: "/", Secure: true, Expires: past},
		{Name: "foreign", Value: "x", Domain: "sjtu.edu.cn.bad.example", Path: "/", Secure: true},
	}, now, core.RoleStudent)

	keysFor := func(raw string) []string {
		u, _ := url.Parse(raw)
		matched := jar.Matching(u, now)
		out := make([]string, len(matched))
		for i, c := range matched {
			out[i] = c.Name
		}
		slices.Sort(out)
		return out
	}

	if got := keysFor("https://i.sjtu.edu.cn/"); !slices.Equal(got, []string{"sid", "wide"}) {
		t.Fatalf("i.sjtu.edu.cn cookies = %v, want [sid wide]", got)
	}
	if got := keysFor("https://jaccount.sjtu.edu.cn/"); !slices.Equal(got, []string{"sso", "wide"}) {
		t.Fatalf("jaccount cookies = %v, want [sso wide]", got)
	}
	if got := keysFor("https://sub.i.sjtu.edu.cn/"); !slices.Equal(got, []string{"wide"}) {
		t.Fatalf("subdomain cookies = %v, want [wide]", got)
	}
	if got := keysFor("http://i.sjtu.edu.cn/"); len(got) != 0 {
		t.Fatalf("insecure http should get no secure cookies, got %v", got)
	}
	if len(jar.Cookies) != 3 {
		t.Fatalf("expected exactly 3 kept cookies, got %d", len(jar.Cookies))
	}
}

func TestTeachingLoginPageIsNotALanding(t *testing.T) {
	for _, u := range []string{
		"https://i.sjtu.edu.cn/xtgl/login_slogin.html?language=zh",
		"https://i.sjtu.edu.cn/jaccountlogin?code=example",
		"https://jaccount.sjtu.edu.cn/jaccount/jalogin",
	} {
		if isTeachingPortalLanding(core.TeachingOrigin, u) {
			t.Error("premature login check", u)
		}
	}
	if !isTeachingPortalLanding(core.TeachingOrigin, "https://i.sjtu.edu.cn/xtgl/index_initMenu.html") {
		t.Fatal("signed-in menu not recognized")
	}
}

func TestIsAllowedSchoolNav(t *testing.T) {
	sites := map[core.Service]string{
		core.ServiceTeaching: core.LoginURL,
		core.ServiceActivity: activity.ActivityOrigin + "/auth",
		core.ServiceWJ:       wj.ListURL,
		core.ServiceShare:    share.ShareOrigin + "/auth/jaccount/callback",
		core.ServicePan:      pan.Origin + "/callback?code=sample",
	}
	for target := range sites {
		origin := loginOrigin(target, "")
		for site, raw := range sites {
			if ok, up := isAllowedSchoolNav(origin, raw); ok != (target == site) || up != "" {
				t.Fatalf("%s navigating to %s: ok=%v up=%q", target, site, ok, up)
			}
		}
		if ok, up := isAllowedSchoolNav(origin, core.JAccountOrigin+"/jaccount/jalogin"); !ok || up != "" {
			t.Fatalf("%s rejected jAccount", target)
		}
		for _, raw := range []string{
			"https://evil.example/phish", "https://user@jaccount.sjtu.edu.cn/",
			"https://activity.sjtu.edu.cn.evil.example/", "https://share.dyweb.sjtu.cn:8000/",
			"https://api-v2.share.dyweb.sjtu.cn/", "http://activity.sjtu.edu.cn/auth",
			"http://share.dyweb.sjtu.cn/", "javascript:void(0)", "file:///foo",
		} {
			if ok, up := isAllowedSchoolNav(origin, raw); ok || up != "" {
				t.Fatalf("%s allowed %s", target, raw)
			}
		}
		if ok, up := isAllowedSchoolNav(origin, "http://i.sjtu.edu.cn/portal?ticket=abc"); ok || (up != "") != (target == core.ServiceTeaching) {
			t.Fatalf("%s unexpected upgrade: ok=%v up=%q", target, ok, up)
		}
	}
	if ok, up := isAllowedSchoolNav(core.TeachingOrigin, "http://i.sjtu.edu.cn/portal?ticket=abc"); ok || up != "https://i.sjtu.edu.cn/portal?ticket=abc" {
		t.Fatalf("http i.sjtu.edu.cn should upgrade to https: ok=%v up=%q", ok, up)
	}
	if ok, _ := isAllowedSchoolNav(loginOrigin(core.ServiceCanvas, ""), core.JAccountOrigin); ok {
		t.Fatal("unsupported login target accepted")
	}
}

func TestGraduateLoginScope(t *testing.T) {
	site := loginOrigin(core.ServiceTeaching, core.RoleGraduate)
	if site != core.GraduateOrigin || !isTeachingPortalLanding(site, core.GraduateLoginURL) ||
		!isTeachingPortalLanding(site, site+"/gsapp/sys/yjsrzfwapp/oauth_sjtu/callback.do") {
		t.Fatal("graduate portal login not recognized")
	}
	for _, raw := range []string{core.LoginURL, core.TeachingOrigin + core.TeachingHome,
		"http://i.sjtu.edu.cn/portal", "https://yjs.sjtu.edu.cn.example.org/gsapp/",
		"http://yjs.sjtu.edu.cn/gsapp/", "https://user@yjs.sjtu.edu.cn/gsapp/"} {
		if ok, up := isAllowedSchoolNav(site, raw); ok || up != "" || isTeachingPortalLanding(site, raw) {
			t.Fatal("unexpected graduate navigation", raw)
		}
	}
	if ok, _ := isAllowedSchoolNav(site, core.JAccountOrigin); !ok || isTeachingPortalLanding(site, core.JAccountOrigin) {
		t.Fatal("jAccount must be allowed but cannot finish login")
	}
	if ok, _ := isAllowedSchoolNav(core.TeachingOrigin, core.GraduateLoginURL); ok {
		t.Fatal("unexpected cross-portal navigation")
	}
	jar := FilterSchoolCookies([]mygo.Cookie{
		{Name: "sid", Domain: "i.sjtu.edu.cn"},
		{Name: "app", Domain: "yjs.sjtu.edu.cn"},
		{Name: "sso", Domain: "jaccount.sjtu.edu.cn"},
		{Name: "wide", Domain: ".sjtu.edu.cn"},
	}, time.Now(), core.RoleGraduate)
	if jar.Role != core.RoleGraduate || len(jar.Cookies) != 2 || jar.Cookies[0].Name != "sso" || jar.Cookies[1].Name != "wide" {
		t.Fatal("graduate login retained unexpected cookies")
	}
}

func TestSharePopupScope(t *testing.T) {
	req := mygo.WindowOpenRequest{URL: core.JAccountOrigin + "/oauth2/authorize", UserInitiated: true}
	if !allowSharePopup(share.ShareOrigin+"/", req) || allowSharePopup(activity.ActivityOrigin, req) {
		t.Fatal("only SHARE should open its jAccount child")
	}
	req.UserInitiated = false
	if allowSharePopup(share.ShareOrigin, req) {
		t.Fatal("scripted popup allowed")
	}
	req.UserInitiated = true
	req.URL = "https://jaccount.sjtu.edu.cn.example.org/"
	if allowSharePopup(share.ShareOrigin, req) {
		t.Fatal("unrelated popup allowed")
	}
}

func TestActivityTokenScope(t *testing.T) {
	now := time.Now()
	cookies := []mygo.Cookie{
		{Name: activityCookie, Domain: ".sjtu.edu.cn", Value: "parent"},
		{Name: activityCookie, Domain: "jaccount.sjtu.edu.cn", Value: "sso"},
		{Name: activityCookie, Domain: "activity.sjtu.edu.cn", Value: "expired", Expires: now.Add(-time.Second)},
		{Name: "other", Domain: "activity.sjtu.edu.cn", Value: "other"},
		{Name: activityCookie, Domain: "activity.sjtu.edu.cn", Value: "%bad%"},
	}
	if siteCookieToken(cookies, now, activityCookie, activity.ActivityOrigin) != "" {
		t.Fatal("accepted an unrelated or stale cookie")
	}
	cookies = append(cookies, mygo.Cookie{Name: "IMPSA-Token", Domain: "activity.sjtu.edu.cn", Value: "a+b%2Fc%3D"})
	if siteCookieToken(cookies, now, activityCookie, activity.ActivityOrigin) != "a+b/c=" {
		t.Fatal("failed to decode the site's cookie")
	}
}

func TestSiteLoginStopsBeforeReadingStorage(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := waitForSiteToken(ctx, core.ServiceShare, nil, nil); !core.IsFailureCode(err, core.ErrCancelled) {
		t.Fatal(err)
	}
	expired, stop := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer stop()
	if _, err := waitForSiteToken(expired, core.ServiceActivity, nil, nil); !core.IsFailureCode(err, core.ErrTimeout) {
		t.Fatal(err)
	}
}

func TestWJTokenScope(t *testing.T) {
	now := time.Now()
	cookies := []mygo.Cookie{
		{Name: wjCookie, Domain: ".sjtu.edu.cn", Value: "parent"},
		{Name: wjCookie, Domain: "jaccount.sjtu.edu.cn", Value: "sso"},
		{Name: wjCookie, Domain: "wj.sjtu.edu.cn", Value: "old", Expires: now.Add(-time.Minute)},
		{Name: activityCookie, Domain: "wj.sjtu.edu.cn", Value: "other"},
		{Name: wjCookie, Domain: "wj.sjtu.edu.cn", Value: "wj%2Btest"},
	}
	if siteCookieToken(cookies, now, wjCookie, wj.Origin) != "wj+test" {
		t.Fatal("wrong questionnaire session")
	}
}

func TestPanLoginScopeAndCallbackCode(t *testing.T) {
	if !SupportsJAccount(core.ServicePan) {
		t.Fatal("pan must support jAccount login")
	}
	if ok, up := isAllowedSchoolNav(pan.Origin, "https://jaccount-api.sjtu.edu.cn/oauth2/authorize"); !ok || up != "" {
		t.Fatalf("pan must allow jaccount-api.sjtu.edu.cn: ok=%v up=%q", ok, up)
	}
	if ok, _ := isAllowedSchoolNav(core.TeachingOrigin, "https://jaccount-api.sjtu.edu.cn/oauth2/authorize"); ok {
		t.Fatal("non-pan services must not allow jaccount-api.sjtu.edu.cn")
	}
	if got := panCallbackCode("https://pan.sjtu.edu.cn/callback?code=one-time-123&state=s"); got != "one-time-123" {
		t.Fatalf("panCallbackCode = %q, want one-time-123", got)
	}
	for _, raw := range []string{
		"https://pan.sjtu.edu.cn/callback?state=s",
		"https://evil.example/callback?code=abc",
		"http://pan.sjtu.edu.cn/callback?code=abc",
		"https://user@pan.sjtu.edu.cn/callback?code=abc",
	} {
		if got := panCallbackCode(raw); got != "" {
			t.Fatalf("panCallbackCode(%q) = %q, want empty", raw, got)
		}
	}
}
