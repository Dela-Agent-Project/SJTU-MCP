package webview

import (
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo"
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
	}, now)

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

func TestIsAllowedSchoolNav(t *testing.T) {
	if ok, up := isAllowedSchoolNav("https://jaccount.sjtu.edu.cn/jaccount/jalogin"); !ok || up != "" {
		t.Fatalf("jaccount https should be allowed: ok=%v up=%q", ok, up)
	}
	if ok, up := isAllowedSchoolNav("http://i.sjtu.edu.cn/portal?ticket=abc"); ok || up != "https://i.sjtu.edu.cn/portal?ticket=abc" {
		t.Fatalf("http i.sjtu.edu.cn should upgrade to https: ok=%v up=%q", ok, up)
	}
	if ok, up := isAllowedSchoolNav("https://evil.example/phish"); ok || up != "" {
		t.Fatalf("foreign origin must be blocked: ok=%v up=%q", ok, up)
	}
}
