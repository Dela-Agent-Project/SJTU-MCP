package services

import (
	"bytes"
	"context"
	"encoding/json"
	"image/png"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"golang.org/x/net/publicsuffix"
	"golang.org/x/net/websocket"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/pan"
)

const jaOrigin = "https://jaccount.sjtu.edu.cn"
const ocOrigin = "https://oc.sjtu.edu.cn"

var qrUUID = regexp.MustCompile(`uuid:\s*"([0-9a-fA-F-]+)"`)

// QRLogin keeps the SSO jar in memory for this login only. Never persist it
// alongside a narrower service token or send it to an MCP client.
func (c *Client) QRLogin(ctx context.Context, service core.Service, withPan bool, show func(string)) error {
	if service != core.ServiceCanvas && service != core.ServicePan {
		return core.NewFailure(core.ErrUsage)
	}
	if err := c.Store.CheckDirectory(); err != nil {
		return err
	}
	if err := c.Store.CheckKeychain(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	client := core.NewManualHTTPClient()
	if c.HTTP != nil {
		client.Transport = c.HTTP.Transport
	}
	client.Jar, _ = cookiejar.New(&cookiejar.Options{PublicSuffixList: publicsuffix.List})
	if service == core.ServiceCanvas {
		if err := c.sessionForCanvas(ctx, client, show); err != nil {
			return err
		}
		if !withPan {
			return nil
		}
	}
	if err := c.connectPan(ctx, client, show); err != nil {
		if service == core.ServiceCanvas {
			return &core.Failure{Code: core.SafeFailure(err).Code, Message: "Canvas 已连接。云盘未连接，请单独运行 sjtu-mcp login pan，避免重复签发 Canvas 令牌。"}
		}
		return err
	}
	return nil
}

func (c *Client) connectPan(ctx context.Context, client *http.Client, show func(string)) error {
	landing, err := qrLanding(ctx, client, pan.LoginURL, show)
	if err != nil {
		return err
	}
	if landing.Host != "pan.sjtu.edu.cn" || landing.Query().Get("code") == "" {
		return core.NewFailure(core.ErrResponse)
	}
	return c.Pan().Connect(ctx, landing.Query().Get("code"))
}

func (c *Client) sessionForCanvas(ctx context.Context, client *http.Client, show func(string)) error {
	landing, err := qrLanding(ctx, client, ocOrigin+"/login/openid_connect", show)
	if err != nil {
		return err
	}
	if landing.Host != "oc.sjtu.edu.cn" {
		return core.NewFailure(core.ErrResponse)
	}
	u, _ := url.Parse(ocOrigin + "/profile/tokens")
	var csrf string
	for _, cookie := range client.Jar.Cookies(u) {
		if cookie.Name == "_csrf_token" {
			csrf, _ = url.PathUnescape(cookie.Value)
		}
	}
	if csrf == "" {
		return core.NewFailure(core.ErrResponse)
	}
	form := url.Values{"access_token[purpose]": {"SJTU-MCP " + time.Now().Format("2006-01-02")}, "access_token[expires_at]": {""}}
	req, _ := http.NewRequestWithContext(ctx, "POST", u.String(), strings.NewReader(form.Encode()))
	req.Header.Set("X-CSRF-Token", csrf)
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Referer", ocOrigin+"/profile/settings")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := client.Do(req)
	if err != nil {
		return core.NewFailure(core.ErrNetwork)
	}
	defer resp.Body.Close()
	var result struct {
		Visible string `json:"visible_token"`
		Real    string `json:"real_token"`
	}
	raw, e := core.ReadBodyLimit(resp.Body, 1<<20, core.ErrResponse)
	if resp.StatusCode/100 != 2 || e != nil || json.Unmarshal(raw, &result) != nil {
		return &core.Failure{Code: core.ErrResponse, Message: "未确认签发结果，请在 Canvas 个人设置检查令牌，或使用 login canvas 手动连接。"}
	}
	if result.Visible == "" {
		result.Visible = result.Real
	}
	return c.LoginToken(ctx, core.ServiceCanvas, result.Visible)
}

func qrLanding(ctx context.Context, client *http.Client, start string, show func(string)) (*url.URL, error) {
	u, _ := url.Parse(start)
	for range 24 {
		if u.User != nil || u.Scheme != "https" || (u.Host != "oc.sjtu.edu.cn" && u.Host != "pan.sjtu.edu.cn" && u.Host != "jaccount.sjtu.edu.cn" && u.Host != "jaccount-api.sjtu.edu.cn") {
			return nil, core.NewFailure(core.ErrDenied)
		}
		if u.Host == "pan.sjtu.edu.cn" && u.Query().Get("code") != "" {
			return u, nil
		}
		req, _ := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
		req.Header.Set("User-Agent", "Mozilla/5.0 SJTU-MCP")
		r, e := client.Do(req)
		if e != nil {
			return nil, core.NewFailure(core.ErrNetwork)
		}
		if r.StatusCode/100 == 3 {
			r.Body.Close()
			u, e = r.Location()
			if e != nil {
				return nil, core.NewFailure(core.ErrResponse)
			}
			continue
		}
		raw, e := core.ReadBodyLimit(r.Body, 4<<20, core.ErrResponse)
		r.Body.Close()
		if e != nil || r.StatusCode != 200 {
			return nil, core.NewFailure(core.ErrResponse)
		}
		if u.Host == "oc.sjtu.edu.cn" {
			return u, nil
		}
		m := qrUUID.FindSubmatch(raw)
		if u.Host != "jaccount.sjtu.edu.cn" || len(m) != 2 {
			return nil, core.NewFailure(core.ErrResponse)
		}
		id := string(m[1])
		if e := scan(ctx, client, id, show); e != nil {
			return nil, e
		}
		u, _ = url.Parse(jaOrigin + "/jaccount/expresslogin?uuid=" + id)
	}
	return nil, core.NewFailure(core.ErrResponse)
}

func scan(ctx context.Context, client *http.Client, id string, show func(string)) error {
	cfg, err := websocket.NewConfig("wss://jaccount.sjtu.edu.cn/jaccount/sub/"+id, jaOrigin)
	if err != nil {
		return core.NewFailure(core.ErrNetwork)
	}
	req, _ := http.NewRequest("GET", jaOrigin+"/jaccount/jalogin", nil)
	for _, cookie := range client.Jar.Cookies(req.URL) {
		req.AddCookie(cookie)
	}
	cfg.Header = req.Header
	conn, err := cfg.DialContext(ctx)
	if err != nil {
		return core.NewFailure(core.ErrNetwork)
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	conn.MaxPayloadBytes = 1 << 16
	deadline, _ := ctx.Deadline()
	_ = conn.SetDeadline(deadline)
	tick := time.NewTicker(55 * time.Second)
	defer tick.Stop()
	done := make(chan struct{})
	defer close(done)
	go func() {
		for {
			if websocket.JSON.Send(conn, map[string]string{"type": "UPDATE_QR_CODE"}) != nil {
				return
			}
			select {
			case <-done:
				return
			case <-tick.C:
			}
		}
	}()
	for {
		var msg struct {
			Type    string
			Payload struct {
				TS  json.Number
				Sig string
			}
		}
		if websocket.JSON.Receive(conn, &msg) != nil {
			return core.NewFailure(core.ErrNetwork)
		}
		if msg.Type == "LOGIN" {
			return nil
		}
		if msg.Type != "UPDATE_QR_CODE" || msg.Payload.Sig == "" || msg.Payload.TS == "" {
			continue
		}
		q := url.Values{"uuid": {id}, "ts": {msg.Payload.TS.String()}, "sig": {msg.Payload.Sig}}
		req, _ := http.NewRequestWithContext(ctx, "GET", jaOrigin+"/jaccount/qrcode?"+q.Encode(), nil)
		r, e := client.Do(req)
		if e != nil {
			return core.NewFailure(core.ErrNetwork)
		}
		data, e := core.ReadBodyLimit(r.Body, 1<<20, core.ErrResponse)
		r.Body.Close()
		if e != nil || r.StatusCode != 200 {
			return core.NewFailure(core.ErrResponse)
		}
		if _, e = png.DecodeConfig(bytes.NewReader(data)); e != nil {
			return core.NewFailure(core.ErrResponse)
		}
		f, e := os.CreateTemp("", "sjtu-qr-*.png")
		if e != nil {
			return core.NewFailure(core.ErrStorage)
		}
		defer os.Remove(f.Name())
		_, e = f.Write(data)
		if f.Close() != nil || e != nil {
			return core.NewFailure(core.ErrStorage)
		}
		show(f.Name())
	}
}
