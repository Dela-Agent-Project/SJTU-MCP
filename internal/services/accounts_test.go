package services

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
)

func TestTeachingLoginAndStatusUseSameRole(t *testing.T) {
	ctx := t.Context()
	store := &core.Store{HomeDir: t.TempDir(), Keyring: servicetest.NewKeyring()}
	c := NewClient(store)
	const teacherHome = `<input id="sessionUserKey" value="hiddenFixture">
		<nav id="jsNav"><a>学生</a><a>教师<span class="glyphicon glyphicon-ok float_r"></span></a></nav>`
	portal := teacherHome
	menuCalls, timetableCalls := 0, 0
	c.HTTP.Transport = servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "i.sjtu.edu.cn" || r.URL.Scheme != "https" {
			t.Fatal("unexpected destination")
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /xtgl/index_initMenu.html":
			menuCalls++
			if r.URL.RawQuery != "" || r.Header.Get("X-Requested-With") != "" {
				t.Fatal("expected a regular portal navigation")
			}
			return servicetest.JSON(200, portal), nil
		case "POST /kbcx/xskbcx_cxXsgrkb.html":
			timetableCalls++
			return servicetest.JSON(200, `{"kbList":[]}`), nil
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
	if err := c.Teaching().ConnectTeaching(ctx, &core.CookieJar{Role: core.RoleTeacher}); err != nil {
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
		if err := c.Teaching().ConnectTeaching(ctx, &core.CookieJar{Role: core.RoleTeacher}); err == nil || strings.Contains(err.Error(), "hiddenFixture") {
			t.Fatal("accepted or exposed an invalid portal response")
		}
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := c.Teaching().ConnectTeaching(cancelled, &core.CookieJar{Role: core.RoleStudent}); !core.IsFailureCode(err, core.ErrCancelled) {
		t.Fatal(err)
	}
	portal = strings.Replace(teacherHome, "教师", "研究生导师", 1)
	check(core.RoleTeacher)
	if err := c.Teaching().ConnectTeaching(ctx, &core.CookieJar{Role: core.RoleStudent}); err != nil {
		t.Fatal(err)
	}
	check(core.RoleStudent)
	if timetableCalls != 3 {
		t.Fatalf("unexpected student requests: %d", timetableCalls)
	}
}

func TestGraduateLoginAndStatusWithoutUndergraduateAccess(t *testing.T) {
	ctx := t.Context()
	c := NewClient(&core.Store{HomeDir: t.TempDir(), Keyring: servicetest.NewKeyring()})
	jar := core.NewCookieJar([]core.CookieRecord{{Name: "sso", Value: "fixture", Domain: "jaccount.sjtu.edu.cn", HostOnly: true, Path: "/", Secure: true}})
	jar.Role = core.RoleGraduate
	status := 200
	checks, undergrad := 0, 0
	c.HTTP.Transport = servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "i.sjtu.edu.cn" {
			undergrad++
			return servicetest.JSON(403, "private"), nil
		}
		switch r.URL.String() {
		case core.GraduateLoginURL:
			checks++
			if r.Header.Get("Cookie") != "" {
				t.Fatal("reused a temporary graduate session")
			}
			resp := servicetest.JSON(302, "")
			resp.Header.Set("Location", core.JAccountOrigin+"/oauth2/authorize")
			return resp, nil
		case core.JAccountOrigin + "/oauth2/authorize":
			if r.Header.Get("Cookie") != "sso=fixture" {
				t.Fatal("missing jAccount cookie")
			}
			resp := servicetest.JSON(302, "")
			resp.Header.Set("Location", core.GraduateOrigin+"/gsapp/callback")
			return resp, nil
		case core.GraduateOrigin + "/gsapp/callback":
			resp := servicetest.JSON(200, "portal")
			resp.Header.Set("Set-Cookie", "app=temporary; Path=/gsapp/; Secure")
			return resp, nil
		}
		if r.URL.Host != "yjs.sjtu.edu.cn" || r.Header.Get("Cookie") != "app=temporary" || r.Method != http.MethodPost {
			t.Fatal("unexpected graduate request", r.URL.Path)
		}
		if status != 200 {
			return servicetest.JSON(status, "private"), nil
		}
		switch r.URL.Path {
		case "/gsapp/sys/wdkbapp/modules/xskcb/xspkjgcx.do":
			return servicetest.JSON(200, `{"code":"0","datas":{"xspkjgcx":{"rows":[]}}}`), nil
		case "/gsapp/sys/wdkbapp/modules/xskcb/xsjxrwcx.do":
			return servicetest.JSON(200, `{"code":"0","datas":{"xsjxrwcx":{"rows":[]}}}`), nil
		}
		t.Fatal("unexpected timetable path", r.URL.Path)
		return nil, nil
	})
	if err := c.Teaching().ConnectTeaching(ctx, jar); err != nil || checks != 1 || undergrad != 0 {
		t.Fatalf("login: checks=%d undergraduate=%d error=%v", checks, undergrad, err)
	}
	if err := c.Teaching().ConnectTeaching(ctx, &core.CookieJar{Role: core.RoleStudent}); !core.IsFailureCode(err, core.ErrDenied) || undergrad != 1 {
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
	c := NewClient(&core.Store{HomeDir: t.TempDir(), Keyring: servicetest.NewKeyring()})
	if err := c.Store.SaveTeachingSession(ctx, &core.CookieJar{Role: core.RoleTeacher}); err != nil {
		t.Fatal(err)
	}
	calls := 0
	c.HTTP.Transport = servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		calls++
		switch calls {
		case 1:
			return servicetest.JSON(403, "private"), nil
		case 2:
			return servicetest.JSON(901, "private"), nil
		case 3:
			if r.URL.String() != core.LoginURL {
				t.Fatal("unexpected renewal URL")
			}
			res := servicetest.JSON(200, "")
			res.Header.Set("Set-Cookie", "sid=fresh; Secure; Path=/")
			return res, nil
		}
		if r.URL.Path != core.TeachingHome || r.Header.Get("Cookie") != "sid=fresh" {
			t.Fatal("lost teacher role or renewed cookie")
		}
		return servicetest.JSON(200, `<input id="sessionUserKey" value="hiddenFixture">`), nil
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
	for _, id := range []core.Service{core.ServiceActivity, core.ServiceShare, core.ServiceWJ} {
		c := NewClient(&core.Store{HomeDir: t.TempDir(), Keyring: servicetest.NewKeyring()})
		if err := c.Store.SaveToken(t.Context(), id, "previous"); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		c.HTTP = &http.Client{Transport: servicetest.Transport(func(r *http.Request) (*http.Response, error) {
			if r.Header.Get("Auth") == "invalid" || r.Header.Get("Authorization") == "Bearer invalid" {
				return servicetest.JSON(401, `{}`), nil
			}
			// Simulate closing the login window during the online check.
			cancel()
			if id == core.ServiceWJ {
				return servicetest.JSON(200, `{"success":true,"data":{"role":0}}`), nil
			}
			if id == core.ServiceActivity {
				return servicetest.JSON(200, `{"code":200,"data":{"id":1}}`), nil
			}
			return servicetest.JSON(200, `{"code":200,"success":true,"data":[{"id":1}]}`), nil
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
