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
	TeachingOrigin = "https://i.sjtu.edu.cn"
	JAccountOrigin = "https://jaccount.sjtu.edu.cn"
	LoginURL       = TeachingOrigin + "/jaccountlogin"
)

var (
	loginHTMLPattern = regexp.MustCompile(`(?i)jaccount|type\s*=\s*["']?password|统一身份认证`)
	// A normal teaching form can mention jAccount in its navigation or help text.
	loginFormPattern = regexp.MustCompile(`(?i)<title[^>]*>[^<]*(?:jaccount|统一身份认证)|<input\b[^>]*\btype\s*=\s*["']?password|location(?:\.href)?\s*=\s*["'][^"']*(?:jaccount\.sjtu\.edu\.cn|/jaccountlogin)`)
)

// SchoolURL validates a URL belonging strictly to i.sjtu.edu.cn or jaccount.sjtu.edu.cn,
// automatically upgrading insecure http://i.sjtu.edu.cn callbacks to HTTPS.
func SchoolURL(raw, base string) (*url.URL, error) {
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
	if strings.EqualFold(parsed.Scheme, "http") && strings.EqualFold(parsed.Host, "i.sjtu.edu.cn") {
		parsed.Scheme = "https"
	}
	origin := strings.ToLower(parsed.Scheme) + "://" + strings.ToLower(parsed.Host)
	if !strings.EqualFold(parsed.Scheme, "https") ||
		(origin != TeachingOrigin && origin != JAccountOrigin) ||
		parsed.User != nil {
		return nil, NewFailure(ErrExpired)
	}
	return parsed, nil
}

func isRejectedStatus(status int) bool {
	return status == 901 || status == http.StatusUnauthorized || status == http.StatusForbidden ||
		(status >= 300 && status < 400)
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

func renewTeachingSSO(ctx context.Context, client *http.Client, jar *CookieJar, now time.Time) error {
	target, err := SchoolURL(LoginURL, "")
	if err != nil {
		return err
	}
	for range 10 {
		resp, err := sendWithJar(ctx, client, jar, http.MethodGet, target, nil, "", now)
		if err != nil {
			if ctx.Err() != nil {
				return NewFailure(ErrCancelled)
			}
			return NewFailure(ErrNetwork)
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
		origin := strings.ToLower(target.Scheme) + "://" + strings.ToLower(target.Host)
		if resp.StatusCode == http.StatusOK && origin == TeachingOrigin {
			return nil
		}
		loc := resp.Header.Get("Location")
		if resp.StatusCode >= 300 && resp.StatusCode < 400 && loc != "" {
			next, uErr := SchoolURL(loc, target.String())
			if uErr != nil {
				return uErr
			}
			target = next
			continue
		}
		if resp.StatusCode == http.StatusOK || isRejectedStatus(resp.StatusCode) {
			break
		}
		return NewFailure(ErrNetwork)
	}
	return NewFailure(ErrExpired)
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
	headers := http.Header{"X-Requested-With": {"XMLHttpRequest"}}
	if form != nil {
		method = http.MethodPost
		headers.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
		headers.Set("Referer", TeachingOrigin+referer)
	}
	query := func() ([]byte, error) {
		resp, err := sendWithJar(reqCtx, client, jar, method, target, headers, form.Encode(), time.Now())
		if err != nil {
			return nil, NewFailure(ErrNetwork)
		}
		defer resp.Body.Close()
		if isRejectedStatus(resp.StatusCode) {
			return nil, NewFailure(ErrExpired)
		}
		if resp.StatusCode != http.StatusOK {
			return nil, NewFailure(ErrNetwork)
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
	data, err := query()
	if IsFailureCode(err, ErrExpired) {
		if err = renewTeachingSSO(reqCtx, client, jar, time.Now()); err == nil {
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
