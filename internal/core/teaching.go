package core

import (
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

var loginHTMLPattern = regexp.MustCompile(`(?i)jaccount|type\s*=\s*["']?password|统一身份认证`)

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

func queryTeaching(ctx context.Context, client *http.Client, jar *CookieJar, target *url.URL, headers http.Header, body string, now time.Time) (json.RawMessage, error) {
	resp, err := sendWithJar(ctx, client, jar, http.MethodPost, target, headers, body, now)
	if err != nil {
		if ctx.Err() != nil {
			return nil, NewFailure(ErrCancelled)
		}
		return nil, NewFailure(ErrNetwork)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		if isRejectedStatus(resp.StatusCode) {
			return nil, NewFailure(ErrExpired)
		}
		return nil, NewFailure(ErrNetwork)
	}
	raw, err := ReadBodyLimit(resp.Body, 4*1024*1024, ErrInvalidData)
	if err != nil {
		if IsFailureCode(err, ErrInvalidData) {
			return nil, err
		}
		if ctx.Err() != nil {
			return nil, NewFailure(ErrCancelled)
		}
		return nil, NewFailure(ErrNetwork)
	}
	trimmed := strings.TrimSpace(string(raw))
	if strings.HasPrefix(trimmed, "<") && loginHTMLPattern.MatchString(trimmed) {
		return nil, NewFailure(ErrExpired)
	}
	if !json.Valid([]byte(trimmed)) {
		return nil, NewFailure(ErrInvalidData)
	}
	return json.RawMessage(trimmed), nil
}

// TeachingPost sends an authenticated XHR POST to i.sjtu.edu.cn, performing at most one
// jAccount SSO renewal attempt on 901/auth rejection before replaying the original form.
func TeachingPost(
	ctx context.Context,
	client *http.Client,
	jar *CookieJar,
	path string,
	referer string,
	form url.Values,
) (json.RawMessage, error) {
	if ctx.Err() != nil {
		return nil, NewFailure(ErrCancelled)
	}
	target, err := SchoolURL(TeachingOrigin+path, "")
	if err != nil || strings.ToLower(target.Scheme)+"://"+strings.ToLower(target.Host) != TeachingOrigin {
		return nil, NewFailure(ErrInvalidData)
	}
	if client == nil {
		client = NewManualHTTPClient()
	}
	reqCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	headers := http.Header{
		"X-Requested-With": {"XMLHttpRequest"},
		"Content-Type":     {"application/x-www-form-urlencoded; charset=UTF-8"},
		"Referer":          {TeachingOrigin + referer},
	}
	encoded := form.Encode()
	now := time.Now()
	data, err := queryTeaching(reqCtx, client, jar, target, headers, encoded, now)
	if err == nil {
		return data, nil
	}
	if !IsFailureCode(err, ErrExpired) {
		if errors.Is(reqCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
			return nil, NewFailure(ErrNetwork)
		}
		return nil, err
	}
	if err := renewTeachingSSO(reqCtx, client, jar, now); err != nil {
		if errors.Is(reqCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
			return nil, NewFailure(ErrNetwork)
		}
		return nil, err
	}
	data, err = queryTeaching(reqCtx, client, jar, target, headers, encoded, now)
	if err != nil && errors.Is(reqCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
		return nil, NewFailure(ErrNetwork)
	}
	return data, err
}
