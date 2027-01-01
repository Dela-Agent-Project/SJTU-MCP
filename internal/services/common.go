package services

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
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

// Client bundles dependencies for campus service operations so tests can inject mocks.
type Client struct {
	Store      *core.Store
	HTTP       *http.Client
	MailDialer MailDialer
	Now        func() time.Time
}

// NewClient constructs a production services Client backed by store.
func NewClient(store *core.Store) *Client {
	if store == nil {
		store = core.DefaultStore()
	}
	return &Client{
		Store: store,
		HTTP:  core.NewManualHTTPClient(),
		Now:   time.Now,
	}
}

func (c *Client) httpClient() *http.Client {
	if c != nil && c.HTTP != nil {
		return c.HTTP
	}
	return core.NewManualHTTPClient()
}

func (c *Client) now() time.Time {
	if c != nil && c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

var (
	ansiEscapePattern = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)`)
	shanghaiLoc       = time.FixedZone("Asia/Shanghai", 8*3600)
)

// StripANSI removes terminal escape sequences.
func StripANSI(s string) string {
	return ansiEscapePattern.ReplaceAllString(s, "")
}

func isBidiControl(r rune) bool {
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
		if unicode.IsControl(r) || isBidiControl(r) {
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
	return plainTextNode(doc, maxRunes)
}

func plainTextNode(doc *html.Node, maxRunes int) string {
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

func (c *Client) publicHTML(ctx context.Context, target string) (*html.Node, error) {
	body, err := c.publicRequest(ctx, target, nil)
	if err != nil {
		return nil, err
	}
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, core.NewFailure(core.ErrResponse)
	}
	return doc, nil
}

const campusLife = "https://campuslife.sjtu.edu.cn"

func campusLifeFilter(campus, query string) (string, string, error) {
	var err error
	if campus != "" {
		campus, err = ValidateKeyword(strings.TrimSuffix(strings.TrimSpace(campus), "校区"))
		if err != nil {
			return "", "", err
		}
	}
	if query != "" {
		query, err = ValidateKeyword(query)
		if err != nil {
			return "", "", err
		}
	}
	return campus, NormalizeSearch(query), nil
}

// Callers construct the URL from a fixed campus address and validated IDs.
// Keep public requests isolated even when the supplied client has a cookie jar.
func (c *Client) publicRequest(ctx context.Context, target string, form url.Values) ([]byte, error) {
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
	if form == nil && strings.HasPrefix(target, campusLife+"/api/") {
		// Campus Life localizes the names and rejects HTML-only requests with HTTP 406.
		req.Header.Set("Accept-Language", "zh-CN")
		req.Header.Set("Accept", "application/json")
	} else if form == nil && (strings.HasSuffix(target, ".json") || strings.HasPrefix(target, minorsAPI)) {
		req.Header.Set("Accept", "application/json")
	} else if form == nil {
		req.Header.Set("Accept", "text/html")
	} else {
		// Without the AJAX headers the campus map can replace Chinese text with '?'.
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
		req.Header.Set("X-Requested-With", "XMLHttpRequest")
	}
	client := core.NewManualHTTPClient()
	client.Transport = c.httpClient().Transport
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

func firstClass(root *html.Node, class string) *html.Node {
	for n := range root.Descendants() {
		if n.Type == html.ElementNode && slices.Contains(strings.Fields(attr(n, "class")), class) {
			return n
		}
	}
	return nil
}

func publicField(n *html.Node) string {
	if n == nil {
		return ""
	}
	return strings.Join(strings.Fields(plainTextNode(n, 500)), " ")
}

// LocalTime formats an RFC 3339 timestamp in Asia/Shanghai.
func LocalTime(raw string) string {
	if raw == "" {
		return ""
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if ts, err := time.Parse(layout, raw); err == nil {
			return ts.In(shanghaiLoc).Format("2006/01/02 15:04")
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

// GetJSON performs a manual-redirect JSON GET with 20s timeout and 8 MiB response cap.
func (c *Client) GetJSON(ctx context.Context, target *url.URL, headers map[string]string) ([]byte, string, error) {
	if ctx.Err() != nil {
		return nil, "", core.NewFailure(core.ErrInterrupted)
	}
	reqCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, target.String(), nil)
	if err != nil {
		return nil, "", core.NewFailure(core.ErrNetwork)
	}
	req.Header.Set("Accept", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, "", core.NewFailure(core.ErrInterrupted)
		}
		return nil, "", core.NewFailure(core.ErrNetwork)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		switch resp.StatusCode {
		case http.StatusBadRequest:
			return nil, "", &core.Failure{Code: core.ErrResponse, Message: "服务拒绝了查询参数。请核对筛选条件或从最新列表重新选择编号。"}
		case http.StatusUnauthorized:
			return nil, "", core.NewFailure(core.ErrExpired)
		case http.StatusForbidden:
			return nil, "", core.NewFailure(core.ErrDenied)
		case http.StatusNotFound:
			return nil, "", core.NewFailure(core.ErrNotFound)
		case http.StatusTooManyRequests:
			return nil, "", core.NewFailure(core.ErrRateLimit)
		default:
			return nil, "", core.NewFailure(core.ErrNetwork)
		}
	}
	body, err := core.ReadBodyLimit(resp.Body, 8*1024*1024, core.ErrResponse)
	if err != nil {
		if core.IsFailureCode(err, core.ErrResponse) {
			return nil, "", err
		}
		if ctx.Err() != nil || errors.Is(err, context.Canceled) {
			return nil, "", core.NewFailure(core.ErrInterrupted)
		}
		return nil, "", core.NewFailure(core.ErrNetwork)
	}
	if !json.Valid(body) {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	return body, resp.Header.Get("Link"), nil
}

// documentExtension recognizes common document containers without extracting
// their contents. This format check cannot establish that a document is safe.
func documentExtension(src io.ReaderAt, size int64) string {
	var header [5]byte
	if _, err := src.ReadAt(header[:], 0); err != nil {
		return ""
	}
	if string(header[:]) == "%PDF-" {
		return ".pdf"
	}
	if string(header[:4]) != "PK\x03\x04" {
		return ""
	}
	doc, err := zip.NewReader(src, size)
	if err != nil {
		return ""
	}
	contentTypes := false
	ext := ""
	for _, f := range doc.File {
		name := strings.ToLower(strings.ReplaceAll(f.Name, `\`, "/"))
		if strings.HasSuffix(name, "vbaproject.bin") {
			return ""
		}
		var kind string
		switch name {
		case "[content_types].xml":
			contentTypes = true
		case "word/document.xml":
			kind = ".docx"
		case "ppt/presentation.xml":
			kind = ".pptx"
		case "xl/workbook.xml":
			kind = ".xlsx"
		}
		if kind != "" {
			if ext != "" {
				return ""
			}
			ext = kind
		}
	}
	if !contentTypes {
		return ""
	}
	return ext
}

// Save to the application's default download directory.
func (c *Client) saveDownload(ctx context.Context, name string, data []byte) (string, error) {
	dir, err := c.Store.DownloadDir()
	if err != nil {
		return "", err
	}
	return saveDownloadIn(ctx, dir, name, data)
}

// Publish a complete file in the chosen directory without replacing an existing one.
func saveDownloadIn(ctx context.Context, dir, name string, data []byte) (string, error) {
	if filepath.Base(name) != name || !filepath.IsLocal(name) || strings.ContainsAny(name, "/\\:") || len(data) == 0 {
		return "", core.NewFailure(core.ErrDownload)
	}
	if ctx.Err() != nil {
		return "", core.NewFailure(core.ErrInterrupted)
	}
	pending, err := os.CreateTemp(dir, ".download-*.part")
	if err != nil {
		return "", core.NewFailure(core.ErrDownload)
	}
	defer os.Remove(pending.Name())
	_, writeErr := pending.Write(data)
	closeErr := pending.Close()
	if writeErr != nil || closeErr != nil {
		return "", core.NewFailure(core.ErrDownload)
	}
	if ctx.Err() != nil {
		return "", core.NewFailure(core.ErrInterrupted)
	}
	path := filepath.Join(dir, name)
	if err := os.Link(pending.Name(), path); err != nil {
		if os.IsExist(err) {
			return "", &core.Failure{Code: core.ErrDownload, Message: "目标文件已存在，请换一个文件名。原文件已保留。"}
		}
		return "", core.NewFailure(core.ErrDownload)
	}
	return path, nil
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
