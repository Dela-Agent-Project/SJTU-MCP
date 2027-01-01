package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const (
	RoleStudent      = "student" // Keep the existing value for undergraduate logins and older clients.
	RoleGraduate     = "graduate"
	RoleTeacher      = "teacher"
	TeachingOrigin   = "https://i.sjtu.edu.cn"
	JAccountOrigin   = "https://jaccount.sjtu.edu.cn"
	LoginURL         = TeachingOrigin + "/jaccountlogin"
	TeachingHome     = "/xtgl/index_initMenu.html"
	GraduateOrigin   = "https://yjs.sjtu.edu.cn"
	graduateApp      = GraduateOrigin + "/gsapp/sys/wdkbapp/"
	GraduateLoginURL = graduateApp + "*default/index.do?THEME=purple&EMAP_LANG=zh"
)

func ValidTeachingRole(role string) bool {
	return TeachingRoleName(role) != ""
}

func TeachingRoleName(role string) string {
	switch role {
	case RoleStudent:
		return "本科生"
	case RoleGraduate:
		return "研究生"
	case RoleTeacher:
		return "教师"
	}
	return ""
}

func TeachingRoleLabel(roles []string) string {
	names := make([]string, len(roles))
	for i, role := range roles {
		names[i] = TeachingRoleName(role)
	}
	return strings.Join(names, "、")
}

var (
	loginHTMLPattern = regexp.MustCompile(`(?i)jaccount|type\s*=\s*["']?password|统一身份认证`)
	// A normal teaching form can mention jAccount in its navigation or help text.
	loginFormPattern = regexp.MustCompile(`(?i)<title[^>]*>[^<]*(?:jaccount|统一身份认证)|<input\b[^>]*\btype\s*=\s*["']?password|location(?:\.href)?\s*=\s*["'][^"']*(?:jaccount\.sjtu\.edu\.cn|/jaccountlogin)`)
)

// SchoolURL validates a URL belonging strictly to i.sjtu.edu.cn or jaccount.sjtu.edu.cn,
// automatically upgrading insecure http://i.sjtu.edu.cn callbacks to HTTPS.
func SchoolURL(raw, base string) (*url.URL, error) {
	return schoolURL(raw, base, TeachingOrigin)
}

// Each portal can redirect only to itself or jAccount.
func schoolURL(raw, base, portal string) (*url.URL, error) {
	var parsed *url.URL
	var err error
	if base != "" {
		b, bErr := url.Parse(base)
		if bErr != nil {
			return nil, NewFailure(ErrExpired)
		}
		ref, rErr := url.Parse(raw)
		if rErr != nil {
			return nil, NewFailure(ErrExpired)
		}
		parsed = b.ResolveReference(ref)
	} else {
		parsed, err = url.Parse(raw)
		if err != nil {
			return nil, NewFailure(ErrExpired)
		}
	}
	if parsed.Scheme == "http" && strings.EqualFold("https://"+parsed.Host, portal) {
		parsed.Scheme = "https"
	}
	origin := strings.ToLower(parsed.Scheme) + "://" + strings.ToLower(parsed.Host)
	if !strings.EqualFold(parsed.Scheme, "https") ||
		(origin != portal && origin != JAccountOrigin) ||
		parsed.User != nil {
		return nil, NewFailure(ErrExpired)
	}
	return parsed, nil
}

func schoolHTTPError(status int) error {
	switch {
	case status == http.StatusForbidden:
		return NewFailure(ErrDenied)
	case status == 901 || status == http.StatusUnauthorized || (status >= 300 && status < 400):
		return NewFailure(ErrExpired)
	default:
		return NewFailure(ErrNetwork)
	}
}

// NewManualHTTPClient builds an HTTP client that never follows redirects automatically.
func NewManualHTTPClient() *http.Client {
	return &http.Client{
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func sendWithJar(ctx context.Context, client *http.Client, jar *CookieJar, method string, target *url.URL, headers http.Header, body string, now time.Time) (*http.Response, error) {
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, target.String(), reader)
	if err != nil {
		return nil, err
	}
	for k, vals := range headers {
		for _, v := range vals {
			req.Header.Add(k, v)
		}
	}
	if cookieHeader := jar.HeaderFor(target, now); cookieHeader != "" {
		req.Header.Set("Cookie", cookieHeader)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	jar.ApplySetCookies(target, resp.Cookies(), now)
	return resp, nil
}

func visitSchoolPortal(ctx context.Context, client *http.Client, jar *CookieJar, portal, entry string) error {
	return visitSchoolPortalPage(ctx, client, jar, portal, entry, nil)
}

func visitSchoolPortalPage(ctx context.Context, client *http.Client, jar *CookieJar, portal, entry string, readPage func(*http.Response, *url.URL) error) error {
	target, err := schoolURL(entry, "", portal)
	if err != nil {
		return err
	}
	for range 10 {
		resp, err := sendWithJar(ctx, client, jar, http.MethodGet, target, nil, "", time.Now())
		if err != nil {
			if ctx.Err() != nil {
				return NewFailure(ErrCancelled)
			}
			return NewFailure(ErrNetwork)
		}
		origin := strings.ToLower(target.Scheme) + "://" + strings.ToLower(target.Host)
		if resp.StatusCode == http.StatusOK && origin == portal && readPage != nil {
			err := readPage(resp, target)
			_ = resp.Body.Close()
			return err
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
		if resp.StatusCode == http.StatusOK && origin == portal {
			return nil
		}
		loc := resp.Header.Get("Location")
		if resp.StatusCode >= 300 && resp.StatusCode < 400 && loc != "" {
			next, uErr := schoolURL(loc, target.String(), portal)
			if uErr != nil {
				return uErr
			}
			target = next
			continue
		}
		if resp.StatusCode == http.StatusOK {
			break
		}
		return schoolHTTPError(resp.StatusCode)
	}
	return NewFailure(ErrExpired)
}

// GraduateTimetable reads only the signed-in student's schedule and course metadata.
// Keep the graduate portal's cookies local to this lookup.
func GraduateTimetable(ctx context.Context, client *http.Client, jar *CookieJar, term string) (schedule, courses []byte, err error) {
	manual := NewManualHTTPClient()
	if client != nil {
		manual.Transport, manual.Timeout = client.Transport, client.Timeout
	}
	jar = jar.Clone()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := visitSchoolPortal(ctx, manual, jar, GraduateOrigin, GraduateLoginURL); err != nil {
		return nil, nil, err
	}
	headers := http.Header{
		"X-Requested-With": {"XMLHttpRequest"},
		"Content-Type":     {"application/x-www-form-urlencoded; charset=UTF-8"},
		"Referer":          {GraduateLoginURL},
	}
	form := url.Values{"XNXQDM": {term}, "XH": {""}}
	post := func(action string) ([]byte, error) {
		target, err := schoolURL(graduateApp+"modules/xskcb/"+action+".do", "", GraduateOrigin)
		if err != nil {
			return nil, err
		}
		return schoolRequest(ctx, manual, jar, http.MethodPost, target, headers, form.Encode(), 4<<20, ErrInvalidData)
	}
	schedule, err = post("xspkjgcx")
	if err != nil {
		return nil, nil, err
	}
	form.Set("pageNumber", "1")
	form.Set("pageSize", "999")
	courses, err = post("xsjxrwcx")
	if err != nil {
		return nil, nil, err
	}
	return schedule, courses, nil
}

// TeachingGet loads a school form or JSON lookup table.
func TeachingGet(ctx context.Context, client *http.Client, jar *CookieJar, path string) ([]byte, error) {
	return teachingRequest(ctx, client, jar, path, "", nil, false)
}

// TeachingDownload only accepts the fixed endpoint for official training plans.
func TeachingDownload(ctx context.Context, client *http.Client, jar *CookieJar, referer string, form url.Values) ([]byte, error) {
	return teachingRequest(ctx, client, jar, "/xtgl/file_cxDownFile.html?gnmkdm=N153540", referer, form, true)
}

// TeachingPost submits an XHR form and expects JSON, even for an empty form.
func TeachingPost(ctx context.Context, client *http.Client, jar *CookieJar, path, referer string, form url.Values) (json.RawMessage, error) {
	if form == nil {
		form = url.Values{}
	}
	raw, err := teachingRequest(ctx, client, jar, path, referer, form, false)
	if err != nil {
		return nil, err
	}
	if !json.Valid(raw) {
		return nil, NewFailure(ErrInvalidData)
	}
	return bytes.TrimSpace(raw), nil
}

func teachingRequest(ctx context.Context, client *http.Client, jar *CookieJar, path, referer string, form url.Values, download bool) ([]byte, error) {
	// All requests here go to i.sjtu.edu.cn, including plan downloads.
	if jar.Role == RoleGraduate {
		return nil, &Failure{Code: ErrDenied, Message: "当前以研究生身份连接，此工具仅接入了本科教学信息服务网。研究生可查本人课表、空档和考试，也可导出课表。"}
	}
	if ctx.Err() != nil {
		return nil, NewFailure(ErrCancelled)
	}
	target, err := SchoolURL(TeachingOrigin+path, "")
	if err != nil || target.Scheme+"://"+target.Host != TeachingOrigin || !strings.HasPrefix(path, "/") {
		return nil, NewFailure(ErrInvalidData)
	}
	if client == nil {
		client = NewManualHTTPClient()
	}
	timeout, limit, overflow := 20*time.Second, int64(4<<20), ErrInvalidData
	if download {
		timeout, limit, overflow = 90*time.Second, 50<<20, ErrTooLarge
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	method := http.MethodGet
	headers := http.Header{}
	if path != TeachingHome {
		headers.Set("X-Requested-With", "XMLHttpRequest")
	}
	if form != nil {
		method = http.MethodPost
		headers.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
		headers.Set("Referer", TeachingOrigin+referer)
	}
	query := func() ([]byte, error) {
		return schoolRequest(reqCtx, client, jar, method, target, headers, form.Encode(), limit, overflow)
	}
	data, err := query()
	if IsFailureCode(err, ErrExpired) {
		if err = visitSchoolPortal(reqCtx, client, jar, TeachingOrigin, LoginURL); err == nil {
			data, err = query()
		}
	}
	if ctx.Err() != nil {
		return nil, NewFailure(ErrCancelled)
	}
	if errors.Is(reqCtx.Err(), context.DeadlineExceeded) {
		return nil, NewFailure(ErrNetwork)
	}
	return data, err
}

func schoolRequest(ctx context.Context, client *http.Client, jar *CookieJar, method string, target *url.URL, headers http.Header, body string, limit int64, overflow FailureCode) ([]byte, error) {
	resp, err := sendWithJar(ctx, client, jar, method, target, headers, body, time.Now())
	if err != nil {
		return nil, NewFailure(ErrNetwork)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, schoolHTTPError(resp.StatusCode)
	}
	raw, err := ReadBodyLimit(resp.Body, limit, overflow)
	if err != nil {
		if IsFailureCode(err, overflow) {
			return nil, err
		}
		return nil, NewFailure(ErrNetwork)
	}
	trimmed := bytes.TrimSpace(raw)
	loginPattern := loginHTMLPattern
	if method == http.MethodGet {
		loginPattern = loginFormPattern
	}
	if len(trimmed) > 0 && trimmed[0] == '<' && loginPattern.Match(trimmed) {
		return nil, NewFailure(ErrExpired)
	}
	return raw, nil
}
