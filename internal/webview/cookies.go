package webview

import (
	"net/url"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/activity"
)

const activityCookie = "IMPSA-Token"

// The site's cookie library percent-encodes values. Keep literal '+' signs
// and reject parent-domain cookies even if the browser would send them.
func activityToken(cookies []mygo.Cookie, now time.Time) string {
	for _, c := range cookies {
		if c.Name != activityCookie || "https://"+strings.TrimPrefix(c.Domain, ".") != activity.ActivityOrigin ||
			(!c.Expires.IsZero() && !c.Expires.After(now)) {
			continue
		}
		if token, err := url.PathUnescape(c.Value); err == nil && token != "" {
			return token
		}
	}
	return ""
}

// Graduate queries create a temporary portal session from jAccount. Validate
// with exactly the cookies we keep, never the WebView's temporary yjs session.
func FilterSchoolCookies(cookies []mygo.Cookie, now time.Time, role string) *core.CookieJar {
	jar := &core.CookieJar{Role: role}
	for _, c := range cookies {
		if c.Name == "" {
			continue
		}
		if !c.Expires.IsZero() && !c.Expires.After(now) {
			continue
		}
		rawDomain := strings.ToLower(strings.TrimSpace(c.Domain))
		hostOnly := !strings.HasPrefix(rawDomain, ".")
		domain := strings.TrimPrefix(rawDomain, ".")
		origin := "https://" + domain
		allowed := (role != core.RoleGraduate && origin == core.TeachingOrigin) ||
			origin == core.JAccountOrigin ||
			(domain == "sjtu.edu.cn" && !hostOnly)
		if !allowed {
			continue
		}
		path := c.Path
		if path == "" {
			path = "/"
		}
		jar.Set(core.CookieRecord{
			Name:     c.Name,
			Value:    c.Value,
			Domain:   domain,
			HostOnly: hostOnly,
			Path:     path,
			Secure:   c.Secure,
			HTTPOnly: c.HTTPOnly,
			SameSite: string(c.SameSite),
			Expires:  c.Expires.UTC(),
		}, now)
	}
	return jar
}
