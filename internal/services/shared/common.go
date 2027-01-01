package shared

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/text/unicode/norm"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

// Public gives unauthenticated services only a clock and transport.
type Public struct {
	Transport http.RoundTripper
	Now       func() time.Time
}

// NewPublic discards the original client's cookies and redirect policy.
func NewPublic(client *http.Client, now func() time.Time) Public {
	p := Public{Now: now}
	if client != nil {
		p.Transport = client.Transport
	}
	return p
}

func (c *Public) Time() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

var (
	ansiEscapePattern = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)`)
	Shanghai          = time.FixedZone("Asia/Shanghai", 8*3600)
)

// StripANSI removes terminal escape sequences.
func StripANSI(s string) string {
	return ansiEscapePattern.ReplaceAllString(s, "")
}

func IsBidiControl(r rune) bool {
	return (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069) || r == 0x200E || r == 0x200F || r == 0x061C
}

// CleanText strips terminal escape codes, control/bidi characters, normalizes whitespace,
// and truncates to maxRunes runes.
func CleanText(value string, maxRunes int) string {
	if maxRunes <= 0 {
		maxRunes = 500
	}
	s := StripANSI(value)
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	var b strings.Builder
	b.Grow(len(s))
	prevSpace := false
	newlines := 0
	for _, r := range s {
		if r == '\n' {
			prevSpace = false
			if newlines < 2 {
				b.WriteByte('\n')
			}
			newlines++
			continue
		}
		if unicode.IsControl(r) || IsBidiControl(r) {
			continue
		}
		if unicode.IsSpace(r) {
			if !prevSpace {
				b.WriteByte(' ')
				prevSpace = true
			}
			newlines = 0
			continue
		}
		prevSpace = false
		newlines = 0
		b.WriteRune(r)
	}
	out := strings.TrimSpace(b.String())
	if utf8.RuneCountInString(out) > maxRunes {
		runes := []rune(out)
		return string(runes[:maxRunes]) + "…"
	}
	return out
}

// CleanField cleans a single-line metadata field.
func CleanField(value string) string {
	return strings.ReplaceAll(CleanText(value, 500), "\n", " ")
}

// PlainTextHTML extracts readable text from HTML without fetching scripts, images, or links.
func PlainTextHTML(rawHTML string, maxRunes int) string {
	if maxRunes <= 0 {
		maxRunes = 2000
	}
	doc, err := html.Parse(strings.NewReader(rawHTML))
	if err != nil {
		// Source markup can contain credentials in attributes and hidden content.
		return ""
	}
	return PlainTextNode(doc, maxRunes)
}

func PlainTextNode(doc *html.Node, maxRunes int) string {
	var parts strings.Builder
	type frame struct {
		node  *html.Node
		after string
	}
	stack := []frame{{node: doc}}
	for len(stack) > 0 {
		top := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if top.after != "" {
			parts.WriteString(top.after)
			continue
		}
		n := top.node
		if n == nil {
			continue
		}
		switch n.Type {
		case html.TextNode:
			parts.WriteString(n.Data)
		case html.ElementNode:
			tag := strings.ToLower(n.Data)
			switch tag {
			case "script", "style", "iframe", "head", "title", "svg", "template", "noscript":
				continue
			}
			hidden := false
			for _, a := range n.Attr {
				if strings.EqualFold(a.Key, "hidden") {
					hidden = true
					break
				}
			}
			if hidden {
				continue
			}
			switch tag {
			case "p", "div", "tr", "li", "h1", "h2", "h3", "h4", "h5", "h6", "blockquote", "pre", "hr", "br":
				parts.WriteByte('\n')
				stack = append(stack, frame{after: "\n"})
			case "td", "th":
				stack = append(stack, frame{after: " "})
			}
			// Push children in reverse order for iterative pre-order traversal.
			var children []*html.Node
			for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
				children = append(children, ch)
			}
			for i := len(children) - 1; i >= 0; i-- {
				stack = append(stack, frame{node: children[i]})
			}
		default:
			var children []*html.Node
			for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
				children = append(children, ch)
			}
			for i := len(children) - 1; i >= 0; i-- {
				stack = append(stack, frame{node: children[i]})
			}
		}
	}
	return CleanText(parts.String(), maxRunes)
}

func (c *Public) HTML(ctx context.Context, target string) (*html.Node, error) {
	body, err := c.Get(ctx, target)
	if err != nil {
		return nil, err
	}
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, core.NewFailure(core.ErrResponse)
	}
	return doc, nil
}

func (c *Public) Get(ctx context.Context, target string) ([]byte, error) {
	return c.request(ctx, target, nil, http.Header{"Accept": {"text/html"}})
}

func (c *Public) GetJSON(ctx context.Context, target, language string) ([]byte, error) {
	headers := http.Header{"Accept": {"application/json"}}
	if language != "" {
		headers.Set("Accept-Language", language)
	}
	return c.request(ctx, target, nil, headers)
}

// PostForm uses the AJAX headers expected by campus sites, including the map.
func (c *Public) PostForm(ctx context.Context, target string, form url.Values) ([]byte, error) {
	return c.request(ctx, target, form, http.Header{
		"Accept":           {"application/json"},
		"Content-Type":     {"application/x-www-form-urlencoded; charset=UTF-8"},
		"X-Requested-With": {"XMLHttpRequest"},
	})
}

// Callers construct the URL from a fixed campus address and validated IDs.
func (c *Public) request(ctx context.Context, target string, form url.Values, headers http.Header) ([]byte, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	method := http.MethodGet
	var data io.Reader
	if form != nil {
		method = http.MethodPost
		data = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(reqCtx, method, target, data)
	if err != nil {
		return nil, core.NewFailure(core.ErrUsage)
	}
	req.Header = headers
	client := core.NewManualHTTPClient()
	client.Transport = c.Transport
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, core.NewFailure(core.ErrInterrupted)
		}
		return nil, core.NewFailure(core.ErrNetwork)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, core.NewFailure(core.ErrNotFound)
	case http.StatusTooManyRequests:
		return nil, core.NewFailure(core.ErrRateLimit)
	default:
		return nil, core.NewFailure(core.ErrNetwork)
	}
	body, err := core.ReadBodyLimit(resp.Body, 4<<20, core.ErrResponse)
	if ctx.Err() != nil {
		return nil, core.NewFailure(core.ErrInterrupted)
	}
	if err != nil || !utf8.Valid(body) {
		return nil, core.NewFailure(core.ErrResponse)
	}
	return body, nil
}

func FirstClass(root *html.Node, class string) *html.Node {
	for n := range root.Descendants() {
		if n.Type == html.ElementNode && slices.Contains(strings.Fields(Attr(n, "class")), class) {
			return n
		}
	}
	return nil
}

func PublicField(n *html.Node) string {
	if n == nil {
		return ""
	}
	return strings.Join(strings.Fields(PlainTextNode(n, 500)), " ")
}

// LocalTime formats an RFC 3339 timestamp in Asia/Shanghai.
func LocalTime(raw string) string {
	if raw == "" {
		return ""
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if ts, err := time.Parse(layout, raw); err == nil {
			return ts.In(Shanghai).Format("2006/01/02 15:04")
		}
	}
	return raw
}

// ValidateKeyword validates a search/filter keyword (1..200 runes, no control chars).
func ValidateKeyword(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" || utf8.RuneCountInString(s) > 200 {
		return "", core.NewFailure(core.ErrUsage)
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return "", core.NewFailure(core.ErrUsage)
		}
	}
	return s, nil
}

// ValidatePage validates an optional 1-based page number (1..10000).
func PageFilter(raw string, number int) (int, string, error) {
	page, err := ValidatePage(number)
	if err != nil {
		return 0, "", err
	}
	if raw != "" {
		raw, err = ValidateKeyword(raw)
	}
	return page, NormalizeSearch(raw), err
}

func ValidatePage(p int) (int, error) {
	if p == 0 {
		return 1, nil
	}
	if p < 1 || p > 10000 {
		return 0, core.NewFailure(core.ErrUsage)
	}
	return p, nil
}

// ValidateLimit validates an optional page size (1..maxLimit).
func ValidateLimit(limit, def, maxLimit int) (int, error) {
	if limit == 0 {
		return def, nil
	}
	if limit < 1 || limit > maxLimit {
		return 0, core.NewFailure(core.ErrUsage)
	}
	return limit, nil
}

// NormalizeSearch folds NFKC and lowercases text for CJK/fullwidth-friendly matching.
func NormalizeSearch(s string) string {
	return strings.ToLower(norm.NFKC.String(s))
}

// FormatRows joins rendered list rows and appends a next-page hint when present.
func FormatRows[T any](items []T, nextPage *int, render func(T) string) string {
	lines := make([]string, 0, len(items))
	for _, it := range items {
		lines = append(lines, render(it))
	}
	body := strings.Join(lines, "\n")
	if body == "" {
		body = "没有匹配的记录。"
	}
	if nextPage != nil && *nextPage > 0 {
		return fmt.Sprintf("%s\n下一页  --page %d", body, *nextPage)
	}
	return body
}

const CampusMap = "https://map.sjtu.edu.cn/"

var CohortPattern = regexp.MustCompile(`^\d{4}$`)
var ISODatePattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// ShanghaiDay formats t as YYYY-MM-DD in Asia/Shanghai.
func ShanghaiDay(t time.Time) string {
	return t.In(Shanghai).Format("2006-01-02")
}

func DayLabel(day int) string {
	days := []rune("一二三四五六日")
	if day < 1 || day > 7 {
		return ""
	}
	return "周" + string(days[day-1])
}

func Failure(code core.FailureCode, message string) error {
	return &core.Failure{Code: code, Message: message}
}
