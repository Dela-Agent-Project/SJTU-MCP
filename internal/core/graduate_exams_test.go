package core

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestGraduateExamOwnerFromInlineAppScript(t *testing.T) {
	for _, tc := range []struct{ html, want string }{
		{`<p>var userId='other';</p><script>var userId = "fixture01";</script>`, "fixture01"},
		{`<script src="other.js">var userId='other';</script>`, ""},
		{`<script>var userId = 'one'; var userId = 'two';</script>`, ""},
		{`<script>var userId = '';</script>`, ""},
		{`<script>var userId = 'fixture01' + suffix;</script>`, ""},
	} {
		got, err := graduateExamOwner([]byte(tc.html))
		if got != tc.want || (err == nil) != (tc.want != "") {
			t.Errorf("owner=%q err=%v", got, err)
		}
	}
}

func TestGraduateExamFormIsAlwaysScoped(t *testing.T) {
	for _, student := range []string{"", "A B", "*"} {
		if _, err := graduateExamForm("202609", student, 1); err == nil {
			t.Fatal("accepted invalid owner")
		}
	}
	form, err := graduateExamForm("202609", "fixture01", 2)
	if err != nil || form.Get("pageNumber") != "2" || form.Get("pageSize") != "10" {
		t.Fatal(form, err)
	}
	var conditions []struct {
		Name, Builder, LinkOpt string
		Value                  *string
	}
	if err := json.Unmarshal([]byte(form.Get("querySetting")), &conditions); err != nil || len(conditions) != 4 {
		t.Fatal(err)
	}
	for i, w := range []struct {
		name, builder string
		value         *string
	}{
		{"XNXQDM", "equal", new("202609")}, {"SFFBKSAP", "equal", new("1")}, {"XH", "equal", new("fixture01")}, {"KSAPWID", "notEqual", nil},
	} {
		g := conditions[i]
		if g.Name != w.name || g.LinkOpt != "AND" || g.Builder != w.builder || (g.Value == nil) != (w.value == nil) || g.Value != nil && *g.Value != *w.value {
			t.Fatalf("invalid condition %v", g)
		}
	}
}

func TestGraduateExamPageUsesScopedTemporarySession(t *testing.T) {
	jar := NewCookieJar([]CookieRecord{
		{Name: "auth", Value: "login", Domain: "jaccount.sjtu.edu.cn", HostOnly: true, Path: "/", Secure: true},
		{Name: "sid", Value: "undergrad", Domain: "i.sjtu.edu.cn", HostOnly: true, Path: "/", Secure: true},
	})
	calls := 0
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		cookie := r.Header.Get("Cookie")
		switch calls {
		case 1:
			if r.URL.String() != graduateExamEntry || cookie != "" {
				t.Fatal("incorrect entry or cookie scope")
			}
			return fakeResp(302, "", map[string]string{"Location": JAccountOrigin + "/oauth2/authorize"}), nil
		case 2:
			if r.URL.Host != "jaccount.sjtu.edu.cn" || cookie != "auth=login" {
				t.Fatal("incorrect login scope")
			}
			return fakeResp(302, "", map[string]string{"Location": graduateOrigin + "/gsapp/callback"}), nil
		case 3:
			if r.URL.Host != "yjs.sjtu.edu.cn" || cookie != "" {
				t.Fatal("incorrect app scope")
			}
			return fakeResp(200, `<script>var userId="fixture01";</script>`, map[string]string{"Set-Cookie": "sid=graduate; Domain=yjs.sjtu.edu.cn; Path=/gsapp/; Secure; HttpOnly"}), nil
		case 4:
			if r.Method != http.MethodPost || r.URL.String() != graduateExamURL || cookie != "sid=graduate" || r.Referer() != graduateExamEntry || r.Header.Get("Origin") != graduateOrigin || r.Header.Get("X-Requested-With") != "XMLHttpRequest" {
				t.Fatal("incorrect exam request")
			}
			want, _ := graduateExamForm("202609", "fixture01", 2)
			if r.PostFormValue("querySetting") != want.Get("querySetting") || r.PostForm.Get("pageNumber") != "2" || r.PostForm.Get("pageSize") != "10" {
				t.Fatal("incorrect exam selection")
			}
			return fakeResp(200, `{}`, nil), nil
		default:
			t.Fatal("excess requests")
			return nil, nil
		}
	})}
	raw, owner, err := GraduateExamPage(t.Context(), client, jar, "202609", 2)
	if err != nil || owner != "fixture01" || string(raw) != "{}" || len(jar.Cookies) != 2 || calls != 4 {
		t.Fatal("incorrect result or persisted app cookies", err)
	}
}

func TestGraduateExamAccessErrors(t *testing.T) {
	for _, tc := range []struct {
		method string
		status int
		want   FailureCode
	}{
		{http.MethodGet, 403, ErrDenied},
		{http.MethodPost, 403, ErrDenied},
		{http.MethodGet, 401, ErrExpired},
		{http.MethodPost, 901, ErrExpired},
	} {
		calls := 0
		client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.Method != tc.method {
				return fakeResp(200, `<script>var userId="fixture01";</script>`, nil), nil
			}
			return fakeResp(tc.status, "private-body", nil), nil
		})}
		raw, owner, err := GraduateExamPage(t.Context(), client, &CookieJar{Role: RoleStudent}, "202609", 1)
		if !IsFailureCode(err, tc.want) || raw != nil || owner != "" || calls > 2 {
			t.Fatalf("%s %d: calls=%d, err=%v", tc.method, tc.status, calls, err)
		}
		message := SafeFailure(err).Message
		if strings.Contains(message, "private-body") || strings.Contains(message, "重新登录") != (tc.want == ErrExpired) ||
			strings.Contains(message, "访问被拒绝") != (tc.want == ErrDenied) {
			t.Fatalf("%s %d: %s", tc.method, tc.status, message)
		}
	}
}

func TestGraduateExamPageRejectsMissingIdentityAndForeignRedirect(t *testing.T) {
	for _, tc := range []struct {
		status  int
		body    string
		headers map[string]string
	}{
		{200, `<script>var userId="";</script>`, nil},
		{302, "", map[string]string{"Location": "https://yjs.sjtu.edu.cn.example.org/"}},
	} {
		calls := 0
		client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls++
			if calls != 1 || r.Method != http.MethodGet {
				t.Fatal("unsafe follow-up request")
			}
			return fakeResp(tc.status, tc.body, tc.headers), nil
		})}
		raw, owner, err := GraduateExamPage(t.Context(), client, &CookieJar{}, "202609", 1)
		if err == nil || raw != nil || owner != "" || calls != 1 {
			t.Fatal("unsafe lookup")
		}
	}
}

func TestGraduateExamOwnerFromPageMeta(t *testing.T) {
	const app = `<script> var pageMeta = {"models":[],"routes":{},"datas":{},"params":{"USERID":"fixture01","USERNAME":"private-name","ROLEID":"private-role"}}; var userId = pageMeta.params.USERID; var roleId = pageMeta.params.ROLEID; var userName = pageMeta.params.USERNAME; var dataRoleId="xs"; </script>`
	for _, tc := range []struct{ label, body, want string }{
		{"observed app", app, "fixture01"},
		{"ignored external script", app + `<script src="external.js">var userId="other";</script>`, "fixture01"},
		{"ignored inert template", app + `<template><script>var userId="other";</script></template>`, "fixture01"},
		{"ignored data script", app + `<script type="application/json">var userId="other";</script>`, "fixture01"},
		{"comment", `<script>/* var pageMeta={"params":{"USERID":"other"}}; var userId=pageMeta.params.USERID; */</script>`, ""},
		{"arbitrary expression", strings.Replace(app, "pageMeta.params.USERID;", "pageMeta.params.USERID + suffix;", 1), ""},
		{"wrong reference", strings.Replace(app, "pageMeta.params.USERID;", "pageMeta.params.USERNAME;", 1), ""},
		{"missing reference", strings.Replace(app, "var userId = pageMeta.params.USERID;", "", 1), ""},
		{"malformed JSON", strings.Replace(app, `"USERID":"fixture01"`, `"USERID":notJSON`, 1), ""},
		{"wrong ID type", strings.Replace(app, `"USERID":"fixture01"`, `"USERID":42`, 1), ""},
		{"duplicate ID", strings.Replace(app, `"USERID":"fixture01"`, `"USERID":"fixture01","USERID":"other"`, 1), ""},
		{"duplicate params", strings.Replace(app, `"params":`, `"params":{"USERID":"other"},"params":`, 1), ""},
		{"conflicting script", app + `<script>var userId="other";</script>`, ""},
		{"invalid identity", strings.Replace(app, "fixture01", "bad id", 1), ""},
	} {
		t.Run(tc.label, func(t *testing.T) {
			got, err := graduateExamOwner([]byte(tc.body))
			if got != tc.want || (err == nil) != (tc.want != "") {
				t.Fatal("unexpected identity result")
			}
			if err != nil && strings.Contains(SafeFailure(err).Message, "private-") {
				t.Fatal("private metadata in error")
			}
		})
	}
}
