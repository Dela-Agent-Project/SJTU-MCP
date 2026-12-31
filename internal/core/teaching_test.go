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
