package services

import (
	"net/http"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/servicetest"
)

func TestQRExchangeSeparatesCredentials(t *testing.T) {
	c := NewClient(&core.Store{HomeDir: t.TempDir(), Keyring: servicetest.NewKeyring()})
	c.HTTP.Transport = servicetest.Transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "pan.sjtu.edu.cn" && (r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "") {
			t.Fatal("Canvas credentials leaked")
		}
		switch r.URL.Path {
		case "/login/openid_connect":
			resp := servicetest.HTML(200, "")
			resp.Header.Add("Set-Cookie", "_csrf_token=local; Path=/; Secure")
			return resp, nil
		case "/profile/tokens":
			if r.Method != "POST" || r.Header.Get("X-CSRF-Token") != "local" || r.FormValue("access_token[purpose]") == "" {
				t.Fatal("missing token form")
			}
			return servicetest.JSON(200, `{"visible_token":"canvas-test"}`), nil
		case "/api/v1/users/self/profile":
			if r.Header.Get("Authorization") != "Bearer canvas-test" {
				t.Fatal("wrong token")
			}
			return servicetest.JSON(200, `{"id":1}`), nil
		case "/user/v1/sign-in/sso-login-redirect/xpw8ou8y":
			resp := servicetest.HTML(302, "")
			resp.Header.Set("Location", "https://pan.sjtu.edu.cn/callback?code=test")
			return resp, nil
		case "/user/v1/sign-in/verify-account-login/xpw8ou8y":
			if r.URL.Query().Get("credential") != "test" {
				t.Fatal("bad code")
			}
			return servicetest.JSON(200, `{"userToken":"pan-test"}`), nil
		case "/user/v1/space/1/personal":
			if r.URL.Query().Get("user_token") != "pan-test" {
				t.Fatal("bad token")
			}
			return servicetest.JSON(200, `{"accessToken":"temporary","libraryId":"lib","spaceId":"space"}`), nil
		}
		t.Fatal("unexpected request")
		return nil, nil
	})
	if e := c.QRLogin(t.Context(), core.ServiceCanvas, true, func(string) { t.Fatal("unexpected QR") }); e != nil {
		t.Fatal(e)
	}
	for _, service := range []core.Service{core.ServiceCanvas, core.ServicePan} {
		if c.CheckService(t.Context(), service).State != "connected" {
			t.Fatal(service)
		}
	}
}
