package services

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/emersion/go-imap/v2"
)

type fakeRing struct {
	mu sync.Mutex
	m  map[string][]byte
}

func newFakeRing() *fakeRing { return &fakeRing{m: map[string][]byte{}} }
func (f *fakeRing) Get(s, k string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, ok := f.m[s+"\x00"+k]
	if !ok {
		return nil, core.ErrSecretMissing
	}
	return slices.Clone(v), nil
}
func (f *fakeRing) Set(s, k string, v []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.m[s+"\x00"+k] = slices.Clone(v)
	return nil
}
func (f *fakeRing) Delete(s, k string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.m, s+"\x00"+k)
	return nil
}

func TestTeachingLoginAndStatusUseSameRole(t *testing.T) {
	ctx := t.Context()
	store := &core.Store{HomeDir: t.TempDir(), Keyring: newFakeRing()}
	c := NewClient(store)
	const teacherHome = `<input id="sessionUserKey" value="hiddenFixture">
		<nav id="jsNav"><a>学生</a><a>教师<span class="glyphicon glyphicon-ok float_r"></span></a></nav>`
	portal := teacherHome
	menuCalls, timetableCalls := 0, 0
	c.HTTP.Transport = rtFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "i.sjtu.edu.cn" || r.URL.Scheme != "https" {
			t.Fatal("unexpected destination")
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /xtgl/index_initMenu.html":
			menuCalls++
			if r.URL.RawQuery != "" || r.Header.Get("X-Requested-With") != "" {
				t.Fatal("expected a regular portal navigation")
			}
			return jsonResp(200, portal), nil
		case "POST /kbcx/xskbcx_cxXsgrkb.html":
			timetableCalls++
			return jsonResp(200, `{"kbList":[]}`), nil
		default:
			t.Fatal("unexpected request", r.URL.Path)
			return nil, nil
		}
	})
	// Credentials from before role selection have no role.
	if err := store.SaveTeachingSession(ctx, &core.CookieJar{}); err != nil {
		t.Fatal(err)
	}
	check := func(role string) {
		t.Helper()
		st := c.CheckService(ctx, core.ServiceTeaching)
		raw, _ := json.Marshal(st)
		if st.State != "connected" || st.Role != role || strings.Contains(string(raw), "hiddenFixture") {
			t.Fatalf("unexpected role or data in status: %s", raw)
		}
	}
	check(core.RoleStudent)
	if err := c.ConnectTeaching(ctx, &core.CookieJar{Role: core.RoleTeacher}); err != nil {
		t.Fatal(err)
	}
	check(core.RoleTeacher)
	if menuCalls != 2 || timetableCalls != 1 {
		t.Fatalf("menu=%d timetable=%d", menuCalls, timetableCalls)
	}
	// A failed or cancelled replacement must leave the last working login intact.
	for _, bad := range []string{
		`<html>hiddenFixture</html>`, `<input id="sessionUserKey" value="">`,
		strings.Replace(teacherHome, "教师", "学生", 1),
		strings.Replace(teacherHome, "教师", "本科生", 1),
		strings.Replace(teacherHome, "教师", "研究生", 1),
	} {
		portal = bad
		if err := c.ConnectTeaching(ctx, &core.CookieJar{Role: core.RoleTeacher}); err == nil || strings.Contains(err.Error(), "hiddenFixture") {
			t.Fatal("accepted or exposed an invalid portal response")
		}
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := c.ConnectTeaching(cancelled, &core.CookieJar{Role: core.RoleStudent}); !core.IsFailureCode(err, core.ErrCancelled) {
		t.Fatal(err)
	}
	portal = strings.Replace(teacherHome, "教师", "研究生导师", 1)
	check(core.RoleTeacher)
	if err := c.ConnectTeaching(ctx, &core.CookieJar{Role: core.RoleStudent}); err != nil {
		t.Fatal(err)
	}
	check(core.RoleStudent)
	if timetableCalls != 3 {
		t.Fatalf("unexpected student requests: %d", timetableCalls)
	}
}

func TestGraduateLoginAndStatusWithoutUndergraduateAccess(t *testing.T) {
	ctx := t.Context()
	c := NewClient(&core.Store{HomeDir: t.TempDir(), Keyring: newFakeRing()})
	jar := core.NewCookieJar([]core.CookieRecord{{Name: "sso", Value: "fixture", Domain: "jaccount.sjtu.edu.cn", HostOnly: true, Path: "/", Secure: true}})
	jar.Role = core.RoleGraduate
	status := 200
	checks, undergrad := 0, 0
	c.HTTP.Transport = rtFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "i.sjtu.edu.cn" {
			undergrad++
			return jsonResp(403, "private"), nil
		}
		switch r.URL.String() {
		case core.GraduateLoginURL:
			checks++
			if r.Header.Get("Cookie") != "" {
				t.Fatal("reused a temporary graduate session")
			}
			resp := jsonResp(302, "")
			resp.Header.Set("Location", core.JAccountOrigin+"/oauth2/authorize")
			return resp, nil
		case core.JAccountOrigin + "/oauth2/authorize":
			if r.Header.Get("Cookie") != "sso=fixture" {
				t.Fatal("missing jAccount cookie")
			}
			resp := jsonResp(302, "")
			resp.Header.Set("Location", core.GraduateOrigin+"/gsapp/callback")
			return resp, nil
		case core.GraduateOrigin + "/gsapp/callback":
			resp := jsonResp(200, "portal")
			resp.Header.Set("Set-Cookie", "app=temporary; Path=/gsapp/; Secure")
			return resp, nil
		}
		if r.URL.Host != "yjs.sjtu.edu.cn" || r.Header.Get("Cookie") != "app=temporary" || r.Method != http.MethodPost {
			t.Fatal("unexpected graduate request", r.URL.Path)
		}
		if status != 200 {
			return jsonResp(status, "private"), nil
		}
		switch r.URL.Path {
		case "/gsapp/sys/wdkbapp/modules/xskcb/xspkjgcx.do":
			return jsonResp(200, `{"code":"0","datas":{"xspkjgcx":{"rows":[]}}}`), nil
		case "/gsapp/sys/wdkbapp/modules/xskcb/xsjxrwcx.do":
			return jsonResp(200, `{"code":"0","datas":{"xsjxrwcx":{"rows":[]}}}`), nil
		}
		t.Fatal("unexpected timetable path", r.URL.Path)
		return nil, nil
	})
	if err := c.ConnectTeaching(ctx, jar); err != nil || checks != 1 || undergrad != 0 {
		t.Fatalf("login: checks=%d undergraduate=%d error=%v", checks, undergrad, err)
	}
	if err := c.ConnectTeaching(ctx, &core.CookieJar{Role: core.RoleStudent}); !core.IsFailureCode(err, core.ErrDenied) || undergrad != 1 {
		t.Fatalf("expected a refused switch, got %v", err)
	}
	st := c.CheckService(ctx, core.ServiceTeaching)
	if st.State != "connected" || st.Role != core.RoleGraduate || checks != 2 || undergrad != 1 ||
		!strings.Contains(FormatStatusLines([]ServiceState{st}), "教务系统（研究生）") {
		t.Fatalf("lost graduate login: %+v", st)
	}
	status = 403
	st = c.CheckService(ctx, core.ServiceTeaching)
	if st.Code != core.ErrDenied || st.State != "unavailable" || st.Role != core.RoleGraduate || strings.Contains(st.Message, "private") || undergrad != 1 {
		t.Fatalf("unexpected access error: %+v", st)
	}
	status = 401
	st = c.CheckService(ctx, core.ServiceTeaching)
	if st.Code != core.ErrExpired || st.State != "expired" || !strings.Contains(st.Message, "login --role graduate") || undergrad != 1 {
		t.Fatalf("unexpected expired login: %+v", st)
	}
}

func TestTeacherPortalPermissionAndRenewal(t *testing.T) {
	ctx := t.Context()
	c := NewClient(&core.Store{HomeDir: t.TempDir(), Keyring: newFakeRing()})
	if err := c.Store.SaveTeachingSession(ctx, &core.CookieJar{Role: core.RoleTeacher}); err != nil {
		t.Fatal(err)
	}
	calls := 0
	c.HTTP.Transport = rtFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		switch calls {
		case 1:
			return jsonResp(403, "private"), nil
		case 2:
			return jsonResp(901, "private"), nil
		case 3:
			if r.URL.String() != core.LoginURL {
				t.Fatal("unexpected renewal URL")
			}
			res := jsonResp(200, "")
			res.Header.Set("Set-Cookie", "sid=fresh; Secure; Path=/")
			return res, nil
		}
		if r.URL.Path != core.TeachingHome || r.Header.Get("Cookie") != "sid=fresh" {
			t.Fatal("lost teacher role or renewed cookie")
		}
		return jsonResp(200, `<input id="sessionUserKey" value="hiddenFixture">`), nil
	})
	if st := c.CheckService(ctx, core.ServiceTeaching); st.Code != core.ErrDenied || st.Role != core.RoleTeacher || calls != 1 {
		t.Fatal("403 should not restart authentication", st)
	}
	for range 2 {
		if st := c.CheckService(ctx, core.ServiceTeaching); st.State != "connected" || st.Role != core.RoleTeacher {
			t.Fatal(st)
		}
	}
	if calls != 5 {
		t.Fatalf("unexpected request count: %d", calls)
	}
}

func TestSiteLoginKeepsPreviousCredentialOnFailureOrCancel(t *testing.T) {
	for _, id := range []core.Service{core.ServiceActivity, core.ServiceShare} {
		c := NewClient(&core.Store{HomeDir: t.TempDir(), Keyring: newFakeRing()})
		if err := c.Store.SaveToken(t.Context(), id, "previous"); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		c.HTTP = &http.Client{Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
			if r.Header.Get("Auth") == "invalid" || r.Header.Get("Authorization") == "Bearer invalid" {
				return jsonResp(401, `{}`), nil
			}
			// Simulate closing the login window during the online check.
			cancel()
			if id == core.ServiceActivity {
				return jsonResp(200, `{"code":200,"data":{"id":1}}`), nil
			}
			return jsonResp(200, `{"code":200,"success":true,"data":[{"id":1}]}`), nil
		})}
		if err := c.LoginToken(ctx, id, "invalid"); !core.IsFailureCode(err, core.ErrExpired) {
			t.Fatalf("%s: expected rejection, got %v", id, err)
		}
		err := c.LoginToken(ctx, id, "replacement")
		cancel()
		if err == nil {
			t.Fatalf("%s: login completed after cancellation", id)
		}
		kept, err := core.WithCredential(t.Context(), c.Store, id, core.ValidateToken, func(value, _ string) (bool, error) {
			return value == "previous", nil
		})
		if err != nil || !kept {
			t.Fatalf("%s: previous credential lost, err=%v", id, err)
		}
	}
}

func TestDirectorySearchNFKC(t *testing.T) {
	for _, q := range []string{"作业", " CaNvAs ", "Ｃａｎｖａｓ 作业"} {
		res := SearchDirectory(q)
		if len(res) != 1 || res[0].URL != "https://oc.sjtu.edu.cn/" {
			t.Fatalf("SearchDirectory(%q) = %+v", q, res)
		}
	}
	for query, want := range map[string]string{
		"图书馆 查书":      "图书馆馆藏检索",
		"传承交大":        "传承 · 交大",
		"传承·交大":       "传承 · 交大",
		"交大ＶＰＮ":       "交大 VPN 指南",
		"交大latex":     "交大 LaTeX",
		"学生社区 传承":     "传承 · 交大",
		"软件与网络 Ｓｌｕｒｍ": "超算平台用户手册",
		"辅修 主修":       "本科培养计划",
		"第二课堂":        "校园活动平台",
		"办事与协作 问卷":    "交大问卷",
		"智能问卷服务平台":    "交大问卷",
		"Ｓｕｒｖｅｙ":      "交大问卷",
		"Ｏｖｅｒｌｅａｆ":    "交大 LaTeX",
	} {
		if res := SearchDirectory(query); len(res) != 1 || res[0].Name != want || res[0].Category == "" {
			t.Fatalf("SearchDirectory(%q) = %+v", query, res)
		}
	}
	if res := SearchDirectory("查书 交大邮箱"); res == nil || len(res) != 0 {
		t.Fatalf("unrelated terms matched %+v", res)
	}
}

func TestDirectoryCategoriesAndLinks(t *testing.T) {
	all := SearchDirectory("")
	groups := map[string]bool{}
	links := map[string]bool{}
	display := FormatDirectory(all)
	for _, site := range all {
		u, err := url.Parse(site.URL)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.Port() != "" || u.User != nil || links[site.URL] || site.Category == "" || site.Name == "" || !IsDirectoryURL(site.URL) {
			t.Fatalf("invalid or duplicate site %+v", site)
		}
		groups[site.Category] = true
		links[site.URL] = true
		if strings.Count(display, "【"+site.Category+"】") != 1 || IsDirectoryURL(site.URL+"#other") {
			t.Fatalf("unexpected grouping or URL handling for %s", site.Name)
		}
	}
	if len(all) != 51 || len(groups) != 7 {
		t.Fatalf("%d sites, %d categories", len(all), len(groups))
	}
	attachments := []DirectoryEntry{{Name: "图一", URL: "a"}, {Name: "图二", URL: "b"}}
	if s := FormatDirectory(attachments); s != "图一  a\n图二  b" {
		t.Fatalf("attachment output changed %s", s)
	}
	if b, err := json.Marshal(attachments); err != nil || strings.Contains(string(b), "category") {
		t.Fatal("attachment JSON changed")
	}
}

func TestCanvasPaginationIsolationAndProjection(t *testing.T) {
	ctx := context.Background()
	store := &core.Store{HomeDir: t.TempDir(), Keyring: newFakeRing()}
	if err := store.SaveToken(ctx, core.ServiceCanvas, "fixture-canvas"); err != nil {
		t.Fatal(err)
	}
	htmlBody := `<head><title>secret</title></head><p>正文 &amp; 内容</p><img src="https://example.org/img"><script>alert(1)</script>`
	client := &Client{
		Store: store,
		HTTP: &http.Client{
			Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
				if r.Header.Get("Authorization") != "Bearer fixture-canvas" {
					return jsonResp(401, `{}`), nil
				}
				switch r.URL.Path {
				case "/api/v1/users/self/profile":
					return jsonResp(200, `{"id":2}`), nil
				case "/api/v1/courses":
					if r.URL.Query().Get("page") == "two" {
						return jsonResp(200, `[{"id":3,"name":"操作系统"}]`), nil
					}
					resp := jsonResp(200, `[{"id":8,"name":"软件工程","course_code":"SE001","term":{"name":"秋季"}}]`)
					resp.Header.Set("Link", `<https://oc.sjtu.edu.cn/api/v1/courses?page=two>; rel="next"`)
					return resp, nil
				case "/api/v1/courses/8/assignments":
					b, _ := json.Marshal([]map[string]any{
						{"id": 42, "name": "小组报告", "description": htmlBody, "submission": map[string]any{"workflow_state": "graded", "missing": true}},
						{"id": 43, "name": "展示", "submission_types": []string{"on_paper"}},
					})
					return jsonResp(200, string(b)), nil
				case "/api/v1/courses/999/files":
					return jsonResp(401, `{}`), nil
				default:
					return jsonResp(404, `{}`), nil
				}
			}),
		},
	}

	courses, _, err := client.ListCanvasCourses(ctx, CanvasListQuery{Query: "操作"})
	if err != nil || len(courses.Items) != 1 || courses.Items[0].ID != 3 {
		t.Fatalf("ListCanvasCourses: %+v err=%v", courses, err)
	}
	assigns, _, err := client.ListCanvasAssignments(ctx, CanvasListQuery{Course: 8})
	if err != nil || len(assigns.Items) != 2 {
		t.Fatalf("ListCanvasAssignments: %+v err=%v", assigns, err)
	}
	if assigns.Items[0].Status != "缺交" || assigns.Items[0].Description != "正文 & 内容" {
		t.Fatalf("unexpected assignment 0: %+v", assigns.Items[0])
	}
	if assigns.Items[1].Status != "线下或无需提交" {
		t.Fatalf("unexpected assignment 1: %+v", assigns.Items[1])
	}
	// Single-course 401 checks profile and yields denied instead of expired.
	if _, _, err := client.ListCanvasFiles(ctx, CanvasFolderQuery{CanvasCourseQuery: CanvasCourseQuery{Course: 999}}); !core.IsFailureCode(err, core.ErrDenied) {
		t.Fatalf("expected denied for forbidden course, got %v", err)
	}
	// Foreign pagination Link must be rejected.
	client.HTTP = &http.Client{
		Transport: rtFunc(func(_ *http.Request) (*http.Response, error) {
			resp := jsonResp(200, `[]`)
			resp.Header.Set("Link", `<https://example.org/steal>; rel="next"`)
			return resp, nil
		}),
	}
	if _, _, err := client.ListCanvasCourses(ctx, CanvasListQuery{}); !core.IsFailureCode(err, core.ErrResponse) {
		t.Fatalf("expected response error on foreign link, got %v", err)
	}
}

func TestShuiyuanAuthorizationTopicAndRevoke(t *testing.T) {
	ctx := context.Background()
	store := &core.Store{HomeDir: t.TempDir(), Keyring: newFakeRing()}

	ch, err := NewShuiyuanAuthorization()
	if err != nil {
		t.Fatal(err)
	}
	parsedURL, _ := url.Parse(ch.URL)
	if parsedURL.Query().Get("scopes") != "read" || parsedURL.Query().Get("padding") != "oaep" {
		t.Fatalf("unexpected auth params: %s", ch.URL)
	}
	block, _ := pem.Decode([]byte(parsedURL.Query().Get("public_key")))
	pubAny, _ := x509.ParsePKIXPublicKey(block.Bytes)
	pub := pubAny.(*rsa.PublicKey)

	encryptPayload := func(nonce string) string {
		raw, _ := json.Marshal(map[string]string{"key": "fixture-water", "nonce": nonce})
		ct, _ := rsa.EncryptOAEP(sha1.New(), rand.Reader, pub, raw, nil)
		return base64.StdEncoding.EncodeToString(ct)
	}
	if _, err := ch.Decode(encryptPayload("wrong-nonce")); !core.IsFailureCode(err, core.ErrAuthorization) {
		t.Fatalf("expected authorization error for wrong nonce, got %v", err)
	}
	cred, err := ch.Decode(encryptPayload(parsedURL.Query().Get("nonce")))
	if err != nil || cred.Key != "fixture-water" {
		t.Fatalf("Decode failed: %+v err=%v", cred, err)
	}
	if err := store.SaveShuiyuan(ctx, cred); err != nil {
		t.Fatal(err)
	}

	revokeFail := true
	client := &Client{
		Store: store,
		HTTP: &http.Client{
			Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
				if r.Header.Get("User-Api-Key") != "fixture-water" {
					return jsonResp(403, `{}`), nil
				}
				switch r.URL.Path {
				case "/session/current.json":
					return jsonResp(200, `{"current_user":{"username":"sjtu"}}`), nil
				case "/t/5.json":
					return jsonResp(200, `{"id":5,"title":"校历","post_stream":{"stream":[9,11],"posts":[{"id":9,"post_number":1,"username":"op","cooked":"<p>一楼</p>"}]}}`), nil
				case "/t/5/posts.json":
					return jsonResp(200, `{"post_stream":{"posts":[{"id":11,"post_number":3,"username":"u2","cooked":"<div>三楼</div>"}]}}`), nil
				case "/user-api-key/revoke":
					if revokeFail {
						return jsonResp(500, `{}`), nil
					}
					return jsonResp(200, `{"success":true}`), nil
				default:
					return jsonResp(404, `{}`), nil
				}
			}),
		},
	}

	topic, _, err := client.ReadShuiyuanTopic(ctx, 5, 2, 1)
	if err != nil || len(topic.Items) != 1 || topic.Items[0].Number != 3 || topic.Items[0].Text != "三楼" {
		t.Fatalf("ReadShuiyuanTopic: %+v err=%v", topic, err)
	}
	// Failed remote revoke must keep local key intact for retry.
	if err := client.RevokeAndLogoutShuiyuan(ctx); !core.IsFailureCode(err, core.ErrRevoke) {
		t.Fatalf("expected revoke error, got %v", err)
	}
	if st := client.CheckService(ctx, core.ServiceShuiyuan); st.State != "connected" {
		t.Fatalf("expected connected after failed revoke, got %+v", st)
	}
	revokeFail = false
	if err := client.RevokeAndLogoutShuiyuan(ctx); err != nil {
		t.Fatalf("RevokeAndLogoutShuiyuan retry failed: %v", err)
	}
	if st := client.CheckService(ctx, core.ServiceShuiyuan); st.State != "signed_out" {
		t.Fatalf("expected signed_out after revoke, got %+v", st)
	}
}

type mockMailSession struct {
	filter      MailSearchFilter
	fetches     int
	onSearch    func()
	uidValidity uint32
	readOnly    bool
	fileBytes   []byte
	streamErr   error
	streamHook  func()
}

func (m *mockMailSession) ListFolders(context.Context) ([]MailFolder, error) {
	total, unread := uint32(2), uint32(1)
	return []MailFolder{{Path: "INBOX", Total: &total, Unread: &unread}}, nil
}
func (m *mockMailSession) OpenReadOnly(context.Context, string) (MailBoxInfo, error) {
	return MailBoxInfo{ReadOnly: m.readOnly, Exists: 2, UIDValidity: m.uidValidity}, nil
}
func (m *mockMailSession) SearchUIDs(_ context.Context, f MailSearchFilter) ([]uint32, error) {
	m.filter = f
	if m.onSearch != nil {
		m.onSearch()
	}
	return []uint32{11, 35}, nil
}
func (m *mockMailSession) FetchMessages(_ context.Context, uids []uint32) ([]MailRawMessage, error) {
	m.fetches++
	now := time.Date(2026, 12, 30, 8, 0, 0, 0, time.UTC)
	var out []MailRawMessage
	for _, uid := range uids {
		out = append(out, MailRawMessage{
			UID:      uid,
			Subject:  "通知",
			From:     []string{"老师 teacher@sjtu.edu.cn"},
			Date:     &now,
			Unread:   true,
			BodyPart: &MailBodyPart{Part: "1", HTML: true},
			Attachments: []MailAttachment{
				{Part: "2", Name: sanitizeAttachmentName("../../测试报告.pdf", "f"), Type: "application/pdf"},
				{Part: "3", Name: sanitizeAttachmentName(`C:\tmp\hello.cmd`, "f"), Type: "text/plain"},
			},
			PartMeta: map[string]partEncoding{},
		})
	}
	return out, nil
}
func (m *mockMailSession) FetchOne(ctx context.Context, uid uint32) (*MailRawMessage, error) {
	list, err := m.FetchMessages(ctx, []uint32{uid})
	if err != nil || len(list) == 0 {
		return nil, core.NewFailure(core.ErrMailID)
	}
	return &list[0], nil
}
func (m *mockMailSession) StreamPart(_ context.Context, _ uint32, part string, _ int64) (io.ReadCloser, error) {
	if m.streamHook != nil {
		m.streamHook()
	}
	if m.streamErr != nil {
		return io.NopCloser(&errReader{err: m.streamErr}), nil
	}
	if part == "1" {
		return io.NopCloser(strings.NewReader("<p>正文 &amp; 内容</p><script>bad()</script>")), nil
	}
	return io.NopCloser(bytes.NewReader(m.fileBytes)), nil
}
func (m *mockMailSession) Close() error { return nil }

type errReader struct{ err error }

func (e *errReader) Read([]byte) (int, error) { return 0, e.err }

type mockMailDialer struct{ sess *mockMailSession }

func (d mockMailDialer) Dial(context.Context, core.MailCredential) (MailSession, error) {
	return d.sess, nil
}

func TestMailCountOnlySearchesUIDs(t *testing.T) {
	ctx := context.Background()
	store := &core.Store{HomeDir: t.TempDir(), Keyring: newFakeRing()}
	if err := store.SaveMail(ctx, core.MailCredential{Address: "student@sjtu.edu.cn", Password: "test"}); err != nil {
		t.Fatal(err)
	}
	sess := &mockMailSession{uidValidity: 101, readOnly: true, streamHook: func() { t.Fatal("unexpected body stream") }}
	client := &Client{Store: store, MailDialer: mockMailDialer{sess: sess}}
	q := MailCountQuery{Folder: "Private", Flagged: true, Unread: true, Since: "2026-10-01", Before: "2026-11-01", From: "teacher", Subject: "期中", Query: "考试"}
	out, text, err := client.CountMail(ctx, q)
	raw, jsonErr := json.Marshal(out)
	if err != nil || jsonErr != nil || string(raw) != `{"total":2}` || text != "共 2 封" || sess.fetches != 0 {
		t.Fatalf("mail count: %s %q fetched=%d err=%v/%v", raw, text, sess.fetches, err, jsonErr)
	}
	c := mailSearchCriteria(sess.filter)
	if !slices.Equal(c.Flag, []imap.Flag{imap.FlagFlagged}) || !slices.Equal(c.NotFlag, []imap.Flag{imap.FlagDeleted, imap.FlagSeen}) ||
		!slices.Equal(c.Text, []string{"考试"}) || !slices.Equal(c.Header, []imap.SearchCriteriaHeaderField{{Key: "Subject", Value: "期中"}, {Key: "From", Value: "teacher"}}) ||
		c.Since.Format(time.DateOnly) != q.Since || c.Before.Format(time.DateOnly) != q.Before {
		t.Fatalf("wrong count criteria: %+v", c)
	}
	sess.readOnly = false
	if _, _, err := client.CountMail(ctx, q); err == nil {
		t.Fatal("expected writable mailbox rejection")
	}
	sess.readOnly = true
	sess.onSearch = func() {
		if err := store.SaveMail(ctx, core.MailCredential{Address: "another@sjtu.edu.cn", Password: "test"}); err != nil {
			t.Fatal(err)
		}
	}
	out, text, err = client.CountMail(ctx, q)
	if err == nil || out.Total != 0 || text != "" || sess.fetches != 0 {
		t.Fatalf("changed account leaked result: %+v %q %v", out, text, err)
	}
}

func TestMailSearchReadAndSafeAttachmentDownload(t *testing.T) {
	ctx := context.Background()
	home := t.TempDir()
	store := &core.Store{HomeDir: home, Keyring: newFakeRing()}
	if err := store.SaveMail(ctx, core.MailCredential{Address: "user@sjtu.edu.cn", Password: "secret"}); err != nil {
		t.Fatal(err)
	}
	payload := []byte{0, 255, 33, 66, 88, 9, 8, 0}
	sess := &mockMailSession{uidValidity: 101, readOnly: true, fileBytes: payload}
	client := &Client{Store: store, MailDialer: mockMailDialer{sess: sess}}

	searched, _, err := client.SearchMail(ctx, MailSearchQuery{MailCountQuery: MailCountQuery{Unread: true, Flagged: true}, Limit: 1})
	if err != nil || !sess.filter.Flagged || !sess.filter.Unread || len(searched.Items) != 1 || searched.NextPage == nil || *searched.NextPage != 2 {
		t.Fatalf("SearchMail: %+v err=%v", searched, err)
	}
	msgID := searched.Items[0].ID

	read, _, err := client.ReadMail(ctx, msgID, "INBOX")
	if err != nil || read.Body != "正文 & 内容" || !read.Unread {
		t.Fatalf("ReadMail: %+v err=%v", read, err)
	}

	// Reject non-attachment part.
	if _, _, err := client.DownloadMailAttachment(ctx, msgID, "INBOX", "1"); !core.IsFailureCode(err, core.ErrAttachment) {
		t.Fatalf("expected attachment error for body part 1, got %v", err)
	}

	a, _, err := client.DownloadMailAttachment(ctx, msgID, "INBOX", "2")
	if err != nil {
		t.Fatalf("DownloadMailAttachment part 2: %v", err)
	}
	b, _, err := client.DownloadMailAttachment(ctx, msgID, "INBOX", "2")
	if err != nil || a.Path == b.Path {
		t.Fatalf("expected unique download paths: %q vs %q err=%v", a.Path, b.Path, err)
	}
	c, _, err := client.DownloadMailAttachment(ctx, msgID, "INBOX", "3")
	if err != nil || !strings.HasSuffix(c.Path, "-hello.cmd.download") {
		t.Fatalf("expected .download suffix for .cmd, got %q err=%v", c.Path, err)
	}
	// Verify real directory containment using EvalSymlinks (safe on Windows short paths & macOS /var).
	realExpected, _ := filepath.EvalSymlinks(filepath.Join(home, "downloads"))
	realActual, _ := filepath.EvalSymlinks(filepath.Dir(a.Path))
	if realActual != realExpected {
		t.Fatalf("attachment dir mismatch: %q != %q", realActual, realExpected)
	}
	for _, it := range []MailDownloadResult{a, b, c} {
		got, err := os.ReadFile(it.Path)
		if err != nil || !bytes.Equal(got, payload) {
			t.Fatalf("attachment bytes mismatch for %s", it.Path)
		}
	}

	// Stale message ID fails on different folder or UIDVALIDITY.
	if _, _, err := client.ReadMail(ctx, msgID, "Archive"); !core.IsFailureCode(err, core.ErrMailID) {
		t.Fatalf("expected mail_id error for wrong folder, got %v", err)
	}
	sess.uidValidity = 102
	if _, _, err := client.ReadMail(ctx, msgID, "INBOX"); !core.IsFailureCode(err, core.ErrMailID) {
		t.Fatalf("expected mail_id error for changed UIDVALIDITY, got %v", err)
	}

	// Transfer error cleans up temporary part file.
	sess.uidValidity = 101
	sess.streamErr = errors.New("stream reset")
	if _, _, err := client.DownloadMailAttachment(ctx, msgID, "INBOX", "2"); !core.IsFailureCode(err, core.ErrDownload) {
		t.Fatalf("expected download error on stream failure, got %v", err)
	}
	entries, _ := os.ReadDir(filepath.Join(home, "downloads"))
	if len(entries) != 3 {
		t.Fatalf("expected no stray .part files left, got %d files", len(entries))
	}
}
