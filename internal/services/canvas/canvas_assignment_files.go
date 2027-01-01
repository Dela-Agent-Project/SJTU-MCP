package canvas

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

// A link in the description is not proof of file access or a verified filename.
type CanvasAssignmentFile struct {
	ID    int    `json:"id"`
	Label string `json:"label,omitempty"`
}

var canvasAssignmentPath = regexp.MustCompile(`^/courses/([1-9][0-9]*)/files/([1-9][0-9]*)(?:/download|/preview)?$`)
var canvasHiddenStyle = regexp.MustCompile(`(?i)(?:^|;)\s*(?:display\s*:\s*none|visibility\s*:\s*(?:hidden|collapse))\s*(?:!\s*important\s*)?(?:;|$)`)

// Only keep visible, same-course file references. Never fetch an embedded URL
// or expose href, data-api-endpoint, verifier or the storage URL to the client.
func canvasAssignmentFiles(raw string, course int) ([]CanvasAssignmentFile, bool) {
	doc, err := html.Parse(strings.NewReader(raw))
	if err != nil {
		return nil, false
	}
	seen := make(map[int]bool)
	var files []CanvasAssignmentFile
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode || n.Data != "a" {
			continue
		}
		href := strings.TrimSpace(shared.Attr(n, "href"))
		if strings.HasPrefix(href, "/") {
			href = canvasOrigin + href
		}
		u, err := url.Parse(href)
		if err != nil || u.User != nil || u.Scheme+"://"+u.Host != canvasOrigin {
			continue
		}
		parts := canvasAssignmentPath.FindStringSubmatch(u.EscapedPath())
		if parts == nil || parts[1] != strconv.Itoa(course) {
			continue
		}
		id, err := strconv.Atoi(parts[2])
		if err != nil || seen[id] || hiddenCanvasLink(n) {
			continue
		}
		if len(files) == 30 {
			return files, true
		}
		seen[id] = true
		label := canvasContentText(shared.CleanField(shared.PlainTextNode(n, 200)))
		files = append(files, CanvasAssignmentFile{ID: id, Label: label})
	}
	return files, false
}

func hiddenCanvasLink(n *html.Node) bool {
	for ; n != nil; n = n.Parent {
		if shared.HasAttr(n, "hidden") || canvasHiddenStyle.MatchString(shared.Attr(n, "style")) {
			return true
		}
		switch n.Data {
		case "script", "style", "iframe", "head", "title", "svg", "template", "noscript":
			return true
		}
	}
	return false
}
