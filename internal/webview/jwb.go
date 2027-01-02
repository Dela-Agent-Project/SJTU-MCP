package webview

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/jwb"
)

//go:embed jwb.js
var jwbScript string

//go:embed jwb_portal.js
var jwbPortalScript string

type schoolPage interface {
	URL() string
	LoadURL(string) error
	LoadHTML(string, string)
	EvalContext(context.Context, string) (any, error)
}

type jwbBrowser struct {
	win     *mygo.Window
	page    schoolPage
	opening atomic.Bool
}

const jwbPortalURL = jwb.JWBPortal + "/ui/task/"

func jwbNavigation(raw string) bool {
	switch httpsOrigin(raw) {
	case core.JAccountOrigin, jwb.JWBPortal, jwb.JWBOrigin:
		return true
	}
	return false
}

// Strip only navigation parameters. Every task must still match a canonical
// InfoPlus URL on the school form origin.
func jwbRoute(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || httpsOrigin(raw) != jwb.JWBOrigin {
		return ""
	}
	route, _ := jwb.JWBTarget(jwb.JWBOrigin + u.EscapedPath())
	return route
}

func jwbStart(raw string) bool {
	return strings.HasSuffix(jwbRoute(raw), "/start")
}

func jwbReview(raw string) string {
	if route := jwbRoute(raw); strings.HasSuffix(route, "/render") {
		return route
	}
	return ""
}

func asJS(value any) string {
	data, _ := json.Marshal(value)
	return string(data)
}

func portalExpr(phase, arg string) string {
	return "(" + jwbPortalScript + ")(" + asJS(phase) + "," + asJS(arg) + ")"
}

// A private worker owns one document. There is no background timer or list
// subscription. A command is required for every navigation or mutation.
type backgroundPage struct {
	*jwbBrowser
	id, start, notice, review, title string
	filled, attempted                bool
}

type pageReply struct {
	jwb.JWBResult
	Digest string `json:"digest,omitempty"`
}

func (b *backgroundPage) js(expr string) pageReply {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	raw, err := b.page.EvalContext(ctx, "JSON.stringify("+expr+")")
	var r pageReply
	s, ok := raw.(string)
	if err != nil || !ok || len(s) > 900*1024 || json.Unmarshal([]byte(s), &r) != nil || r.Status == "" {
		return pageReply{JWBResult: jwb.JWBResult{Status: "unavailable"}}
	}
	return r
}

func (b *backgroundPage) result(status string) *jwb.JWBResult {
	return &jwb.JWBResult{Status: status, SessionID: b.id, ReviewURL: b.review}
}

func (b *backgroundPage) handle(q jwb.JWBRequest) *jwb.JWBResult {
	if q.SessionID == "" {
		return b.result("unsupported")
	}
	if q.Op == "access" && (q.Access == nil || q.Access.Validate() != nil) {
		return b.result("unsupported")
	}
	if q.Op == "access" && q.Access.Action == "release" {
		if b.id != "" && (q.SessionID != b.id || q.Access.SessionID != b.id) {
			return b.result("unsupported")
		}
		*b = backgroundPage{jwbBrowser: b.jwbBrowser}
		b.page.LoadHTML("<!doctype html><title>交我办</title>", "")
		return b.result("released")
	}
	lock := lockSchoolSession()
	if lock == nil {
		return b.result("busy")
	}
	defer lock.Unlock()
	if q.Op == "access" {
		return b.access(*q.Access, q.SessionID)
	}
	if b.id != q.SessionID || b.review == "" || b.review != q.ReviewURL || b.attempted && q.Op != "inspect" && q.Op != "preview" ||
		q.Snapshot == "" || q.Access != nil {
		return b.result("stale")
	}
	if httpsOrigin(b.page.URL()) == core.JAccountOrigin {
		return b.result("login_required")
	}
	if jwbReview(b.page.URL()) != b.review {
		return b.result("stale")
	}
	switch q.Op {
	case "save":
		if !b.filled {
			return b.result("unsupported")
		}
		return b.save(q)
	case "inspect", "preview", "fill":
	default:
		return b.result("unsupported")
	}
	// Check the step and snapshot in the same JavaScript execution as the
	// edit, including after each page-driven cascade.
	r := b.js(b.guarded(fieldExpr(q))).JWBResult
	if q.Op == "inspect" && r.Status == "ready" {
		r.DraftControl = b.js(b.draftExpr("capability")).Status
		if b.attempted {
			r.DraftControl = "attempted"
		}
	}
	if q.Op == "fill" {
		b.filled = r.Status == "filled"
	}
	r.SessionID, r.ReviewURL = b.id, b.review
	return &r
}

func fieldExpr(q jwb.JWBRequest) string {
	data := jwb.JWBRequest{Op: q.Op, Snapshot: q.Snapshot, Values: q.Values, Overwrite: q.Overwrite}
	return "(" + jwbScript + ")(" + asJS(data) + ")"
}

func (b *backgroundPage) draftExpr(phase string) string {
	return portalExpr(phase, b.review)
}

func (b *backgroundPage) guarded(body string) string {
	return "(" + b.draftExpr("guard") + ".status==='ready' && document.title.trim()===" + asJS(b.title) + "?(" + body + "):{status:'unsupported'})"
}

// Retry only observations. Clicks that interrupt evaluation may already have
// navigated the page and must never be repeated to obtain a response.
func pollStatus(timeout time.Duration, read func() string) string {
	end := time.Now().Add(timeout)
	for {
		status := read()
		if (status != "waiting" && status != "unavailable") || time.Now().After(end) {
			return status
		}
		time.Sleep(300 * time.Millisecond)
	}
}

func (b *backgroundPage) portal(login bool) string {
	if b.page.LoadURL(jwbPortalURL) != nil {
		return "error"
	}
	timeout := 18 * time.Second
	if login {
		timeout = 180 * time.Second
	}
	shown := false
	if b.win != nil {
		defer b.win.Hide()
	}
	return pollStatus(timeout, func() string {
		origin := httpsOrigin(b.page.URL())
		if origin == core.JAccountOrigin {
			if !login || b.win == nil {
				return "login_required"
			}
			if !shown {
				b.win.Show()
				shown = true
			}
		}
		if origin != jwb.JWBPortal {
			return "waiting"
		}
		return b.js(portalExpr("portal", "")).Status
	})
}

// Wait for a visible tab even if the portal's text loaded first. Only a
// definite "waiting" means that no click has taken place.
func (b *backgroundPage) openPending() bool {
	until := time.Now().Add(10 * time.Second)
	for time.Now().Before(until) {
		switch b.js(portalExpr("pending", "")).Status {
		case "waiting":
			time.Sleep(300 * time.Millisecond)
		case "clicked", "unavailable":
			// Navigation can interrupt evaluation. Require the pending list
			// to prove what happened, without ever dispatching a second click.
			return true
		default:
			return false
		}
	}
	return false
}

func (b *backgroundPage) access(q jwb.Access, id string) *jwb.JWBResult {
	if q.Action == "begin" {
		if b.id != id || q.SessionID != id || b.notice == "" || b.start == "" || b.page.URL() != b.start {
			return b.result("notice_changed")
		}
		notice := b.notice
		b.notice = ""
		r := b.js("location.href===" + asJS(b.start) + "&&document.title.trim()===" + asJS(b.title) + "?" + portalExpr("begin", notice) + ":{status:'unsupported'}")
		if r.Status != "started" && r.Status != "unavailable" {
			return b.result("notice_changed")
		}
		return b.arrival(id, "", true)
	}
	if b.id != "" {
		return b.result("busy")
	}
	state := b.portal(q.Action == "login")
	if state == "login_required" {
		return b.result("login_required")
	}
	if state != "portal" {
		return b.result("portal_unavailable")
	}
	if q.Action == "login" {
		return b.result("ready")
	}
	if q.Action != "open" {
		return b.result("unsupported")
	}
	var target string
	if q.Target != "" {
		var err error
		target, err = jwb.JWBTarget(q.Target)
		if err != nil || b.page.LoadURL(target) != nil {
			return b.result("unsupported")
		}
	} else {
		if q.Category != "" {
			state := b.js(portalExpr("category", q.Category)).Status
			if state != "clicked" {
				return b.entryResult(state)
			}
		}
		locate := pollStatus(7*time.Second, func() string {
			return b.js(portalExpr("locate", q.ServiceName)).Status
		})
		if locate != "found" {
			return b.entryResult(locate)
		}
		b.opening.Store(true)
		defer b.opening.Store(false)
		r := b.js(portalExpr("service", q.ServiceName))
		if r.Status != "clicked" && r.Status != "unavailable" {
			return b.entryResult(r.Status)
		}
	}
	return b.arrival(id, target, false)
}

func (b *backgroundPage) entryResult(status string) *jwb.JWBResult {
	switch status {
	case "ambiguous":
		return b.result("ambiguous_entry")
	case "waiting":
		return b.result("entry_not_found")
	default:
		return b.result("unsupported_entry")
	}
}

func (b *backgroundPage) arrival(id, target string, afterStart bool) *jwb.JWBResult {
	until := time.Now().Add(15 * time.Second)
	for time.Now().Before(until) {
		time.Sleep(250 * time.Millisecond)
		raw := b.page.URL()
		if httpsOrigin(raw) == core.JAccountOrigin {
			return b.result("login_required")
		}
		if review := jwbReview(raw); review != "" {
			if jwbReview(target) != "" && review != target {
				return b.result("target_changed")
			}
			r := b.js(portalExpr("guard", review) + ".status==='ready'?{status:'ready',title:document.title.trim()}:{status:'waiting'}")
			if r.Status != "ready" || r.Title == "" || len(r.Title) > 1024 {
				continue
			}
			b.id, b.review, b.title = id, review, r.Title
			out := b.result("opened")
			out.Title = r.Title
			return out
		}
		if !afterStart && jwbStart(raw) && jwbReview(target) == "" {
			path, _, _ := strings.Cut(raw, "?")
			if target != "" && strings.TrimRight(path, "/") != target {
				return b.result("target_changed")
			}
			r := b.js(portalExpr("notice", ""))
			if r.Status != "notice" || r.Notice == "" || len(r.Notice) > 24000 || r.Title == "" || len(r.Title) > 1024 || b.page.URL() != raw {
				continue
			}
			b.id, b.start, b.notice, b.title = id, raw, r.Notice, strings.TrimSpace(r.Title)
			out := b.result("notice")
			out.Title, out.Notice = b.title, b.notice
			return out
		}
	}
	if jwbReview(b.page.URL()) != "" {
		return b.result("not_editable")
	}
	if jwbStart(b.page.URL()) && !afterStart {
		return b.result("unsupported_notice")
	}
	return b.result("unverified")
}

func (b *backgroundPage) digest(salt string) string {
	expr := b.guarded(fieldExpr(jwb.JWBRequest{Op: "digest", Snapshot: salt}))
	until := time.Now().Add(4 * time.Second)
	for time.Now().Before(until) {
		r := b.js(expr)
		if r.Status == "waiting" {
			time.Sleep(80 * time.Millisecond)
			continue
		}
		if r.Status == "digest" && len(r.Digest) == 64 {
			if _, err := hex.DecodeString(r.Digest); err == nil {
				return r.Digest
			}
		}
		break
	}
	return ""
}

func (b *backgroundPage) save(q jwb.JWBRequest) *jwb.JWBResult {
	salt := rand.Text()
	before := b.digest(salt)
	if before == "" {
		return b.result("unsupported")
	}
	// A draft may be incomplete. Reject invalid values in nonempty controls.
	// No form validity flag is overridden. The site decides whether to save.
	check := "(()=>{const r=" + fieldExpr(q) + "; if(r.status!=='checked')return {status:'stale'}; if(r.invalid.length)return {status:'invalid'};return " + b.draftExpr("save") + "})()"
	b.attempted = true
	action := b.js(b.guarded(check))
	switch action.Status {
	case "no_save", "invalid", "stale", "unsupported":
		b.attempted = false
		return b.result(action.Status)
	case "save_attempted":
	default:
		return b.result("unverified")
	}
	uncertain := b.result("unverified")
	receipt := pollStatus(6*time.Second, func() string { return b.js(b.draftExpr("receipt")).Status })
	if receipt == "save_error" || b.portal(false) != "portal" || !b.openPending() {
		return uncertain
	}
	link := pollStatus(8*time.Second, func() string { return b.js(b.draftExpr("lookup")).Status })
	if link != "found" || b.page.LoadURL(b.review) != nil {
		return uncertain
	}
	until := time.Now().Add(12 * time.Second)
	for time.Now().Before(until) {
		time.Sleep(350 * time.Millisecond)
		if jwbReview(b.page.URL()) == b.review && b.digest(salt) == before {
			return b.result("saved")
		}
	}
	return uncertain
}
