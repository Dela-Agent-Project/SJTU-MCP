package core

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func fakeResp(status int, body string, headers map[string]string) *http.Response {
	h := http.Header{}
	for k, v := range headers {
		h.Add(k, v)
	}
	return &http.Response{
		StatusCode: status,
		Header:     h,
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestTeachingPost901RenewsOnceAndUpgradesHTTPCallback(t *testing.T) {
	jar := NewCookieJar([]CookieRecord{
		{Name: "auth", Value: "secret-sso", Domain: "jaccount.sjtu.edu.cn", HostOnly: true, Path: "/", Secure: true},
		{Name: "sid", Value: "old", Domain: "i.sjtu.edu.cn", HostOnly: true, Path: "/", Secure: true},
	})
	var calls []*http.Request
	steps := []*http.Response{
		fakeResp(901, "", nil),
		fakeResp(302, "", map[string]string{"Location": JAccountOrigin + "/signin"}),
		fakeResp(302, "", map[string]string{"Location": "http://i.sjtu.edu.cn/return?ticket=private-ticket"}),
		fakeResp(302, "", map[string]string{"Location": "/home", "Set-Cookie": "sid=new; Path=/; HttpOnly; Secure"}),
		fakeResp(200, "<html>Portal</html>", nil),
		fakeResp(200, `{"kbList":[]}`, nil),
	}
	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls = append(calls, r.Clone(r.Context()))
			next := steps[0]
			steps = steps[1:]
			return next, nil
		}),
	}
	raw, err := TeachingPost(context.Background(), client, jar, "/kbcx/xskbcx_cxXsgrkb.html", "/kbcx/index", url.Values{"xnm": {"2026"}})
	if err != nil {
		t.Fatalf("TeachingPost failed: %v", err)
	}
	if string(raw) != `{"kbList":[]}` {
		t.Fatalf("unexpected body: %s", raw)
	}
	if len(calls) != 6 {
		t.Fatalf("expected 6 calls, got %d", len(calls))
	}
	for i, c := range calls {
		if c.URL.Scheme != "https" {
			t.Fatalf("call %d used non-https scheme %s", i, c.URL.Scheme)
		}
	}
	if calls[2].Header.Get("Cookie") != "auth=secret-sso" {
		t.Fatalf("expected jaccount cookie on call 2, got %q", calls[2].Header.Get("Cookie"))
	}
	if calls[5].Header.Get("Cookie") != "sid=new" {
		t.Fatalf("expected renewed sid=new on call 5, got %q", calls[5].Header.Get("Cookie"))
	}
}

func TestTeachingForbiddenDoesNotRenewSession(t *testing.T) {
	calls := 0
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		return fakeResp(http.StatusForbidden, "private-body", nil), nil
	})}
	_, err := TeachingPost(t.Context(), client, &CookieJar{Role: RoleStudent}, "/kbcx/x", "/ref", nil)
	if !IsFailureCode(err, ErrDenied) || calls != 1 || strings.Contains(err.Error(), "private-body") {
		t.Fatalf("calls=%d, err=%v", calls, err)
	}
}

func TestTeachingGetRenewsLoginPageAndAcceptsOrdinaryForm(t *testing.T) {
	const page = `<a href="/jaccountlogin">统一身份认证</a><input id="xh_id" value="student">`
	jar := NewCookieJar(nil)
	var calls int
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != http.MethodGet {
			t.Errorf("expected GET, got %s", r.Method)
		}
		switch calls {
		case 1:
			return fakeResp(200, `<form><input type="password"></form>`, nil), nil
		case 2:
			if r.URL.String() != LoginURL {
				t.Errorf("unexpected renewal URL %s", r.URL)
			}
			return fakeResp(200, "ok", map[string]string{"Set-Cookie": "sid=renewed; Path=/; Secure"}), nil
		default:
			if r.URL.Path != "/form" || r.Header.Get("Cookie") != "sid=renewed" {
				t.Errorf("original request was not retried with the new session")
			}
			return fakeResp(200, page, nil), nil
		}
	})}
	body, err := TeachingGet(t.Context(), client, jar, "/form")
	if err != nil || calls != 3 || string(body) != page {
		t.Fatalf("calls=%d, response=%q, err=%v", calls, body, err)
	}
}

func TestTeachingSSORejectsUntrustedOriginsAndLoops(t *testing.T) {
	badTargets := []string{
		"https://other.test/",
		"https://i.sjtu.edu.cn.example.org/",
		"https://i.sjtu.edu.cn:444/login",
		"http://jaccount.sjtu.edu.cn/login",
		"https://user@i.sjtu.edu.cn/",
	}
	for _, loc := range badTargets {
		if _, err := SchoolURL(loc, TeachingOrigin); !IsFailureCode(err, ErrExpired) {
			t.Fatalf("expected expired for %s, got %v", loc, err)
		}
	}
	count := 0
	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			count++
			if count == 1 {
				return fakeResp(901, "", nil), nil
			}
			return fakeResp(302, "", map[string]string{"Location": "/loop"}), nil
		}),
	}
	_, err := TeachingPost(context.Background(), client, &CookieJar{}, "/kbcx/x", "/ref", url.Values{})
	if !IsFailureCode(err, ErrExpired) {
		t.Fatalf("expected expired on redirect loop, got %v", err)
	}
	if count > 11 {
		t.Fatalf("redirect loop exceeded cap: %d calls", count)
	}
}

func TestTeachingPostSanitizesUpstreamErrorsAndHonorsCancellation(t *testing.T) {
	client := &http.Client{
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return nil, errors.New("ticket=secret-leak")
		}),
	}
	_, err := TeachingPost(context.Background(), client, &CookieJar{}, "/kbcx/x", "/ref", url.Values{})
	if !IsFailureCode(err, ErrNetwork) || strings.Contains(err.Error(), "secret-leak") {
		t.Fatalf("expected sanitized network error, got %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = TeachingPost(ctx, client, &CookieJar{}, "/kbcx/x", "/ref", url.Values{})
	if !IsFailureCode(err, ErrCancelled) {
		t.Fatalf("expected cancelled for pre-canceled context, got %v", err)
	}
}

func TestGraduateTimetableUsesScopedTemporarySession(t *testing.T) {
	jar := NewCookieJar([]CookieRecord{
		{Name: "auth", Value: "login", Domain: "jaccount.sjtu.edu.cn", HostOnly: true, Path: "/", Secure: true},
		{Name: "sid", Value: "undergrad", Domain: "i.sjtu.edu.cn", HostOnly: true, Path: "/", Secure: true},
	})
	calls := 0
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Scheme != "https" {
			t.Fatal(r.URL)
		}
		cookie := r.Header.Get("Cookie")
		switch calls {
		case 1:
			if r.URL.String() != GraduateLoginURL || cookie != "" {
				t.Fatal(r.URL, cookie)
			}
			return fakeResp(302, "", map[string]string{"Location": JAccountOrigin + "/oauth2/authorize"}), nil
		case 2:
			if r.URL.Host != "jaccount.sjtu.edu.cn" || cookie != "auth=login" {
				t.Fatal(r.URL, cookie)
			}
			return fakeResp(302, "", map[string]string{"Location": "http://yjs.sjtu.edu.cn/gsapp/callback?code=private"}), nil
		case 3:
			if r.URL.Host != "yjs.sjtu.edu.cn" || cookie != "" {
				t.Fatal(r.URL, cookie)
			}
			return fakeResp(200, "ok", map[string]string{"Set-Cookie": "sid=graduate; Domain=yjs.sjtu.edu.cn; Path=/gsapp/; Secure; HttpOnly"}), nil
		}
		if r.Method != http.MethodPost || r.URL.Host != "yjs.sjtu.edu.cn" || cookie != "sid=graduate" || r.Referer() != GraduateLoginURL ||
			r.Header.Get("X-Requested-With") != "XMLHttpRequest" || r.PostFormValue("XNXQDM") != "202609" || !r.PostForm.Has("XH") || r.PostForm.Get("XH") != "" {
			t.Fatal(r.URL, cookie, r.PostForm)
		}
		if calls == 4 && strings.HasSuffix(r.URL.Path, "/xspkjgcx.do") {
			return fakeResp(200, "schedule", nil), nil
		}
		if calls == 5 && strings.HasSuffix(r.URL.Path, "/xsjxrwcx.do") && r.PostFormValue("pageNumber") == "1" && r.PostFormValue("pageSize") == "999" {
			return fakeResp(200, "courses", nil), nil
		}
		t.Fatal(r.URL)
		return nil, nil
	})}
	a, b, err := GraduateTimetable(t.Context(), client, jar, "202609")
	if err != nil || string(a) != "schedule" || string(b) != "courses" || len(jar.Cookies) != 2 {
		t.Fatal(err, jar)
	}
}

func TestGraduateTimetableRejectsUntrustedRedirects(t *testing.T) {
	for _, target := range []string{"https://yjs.sjtu.edu.cn.example.org/", "https://user@yjs.sjtu.edu.cn/", "https://yjs.sjtu.edu.cn:8443/", TeachingOrigin + "/", "http://jaccount.sjtu.edu.cn/login"} {
		calls := 0
		client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls++
			if calls > 1 {
				t.Fatal("unexpected redirect", r.URL.Host)
			}
			return fakeResp(302, "", map[string]string{"Location": target + "?ticket=private"}), nil
		})}
		_, _, err := GraduateTimetable(t.Context(), client, &CookieJar{}, "202609")
		if calls != 1 || !IsFailureCode(err, ErrExpired) || strings.Contains(err.Error(), "private") {
			t.Fatal(target, err)
		}
	}
	if _, err := SchoolURL(GraduateLoginURL, TeachingOrigin); !IsFailureCode(err, ErrExpired) {
		t.Fatal("unexpected undergraduate redirect", err)
	}
}
