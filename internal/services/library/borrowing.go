package library

import (
	"context"
	"regexp"
	"strings"

	"golang.org/x/net/html"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

type BorrowingQuery struct {
	Query string `json:"query,omitempty" jsonschema:"在本机按关键词筛选整节规则，如续借、预约、短期外借。留空查全部。"`
}
type BorrowingSection struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}
type BorrowingRules struct {
	Items []BorrowingSection `json:"items"`
	URL   string             `json:"url"`
}

var ruleHeading = regexp.MustCompile(`^[0-9]+[.、](借书|还书|续借|预约|催还)[：:]$`)

// The rules table uses a merged cell for readers who need separate approval.
// Keep that approval text intact instead of assigning the student loan period.
func borrowingLimits(table *html.Node) (string, error) {
	var lines []string
	var labels []string
	for row := range table.Descendants() {
		if row.Type != html.ElementNode || row.Data != "tr" {
			continue
		}
		var fields []string
		merged := false
		for cell := range row.ChildNodes() {
			if cell.Type != html.ElementNode || cell.Data != "td" && cell.Data != "th" {
				continue
			}
			if shared.Attr(cell, "colspan") == "5" && len(fields) == 1 {
				merged = true
			}
			fields = append(fields, shared.PublicField(cell))
		}
		// Ignore blank spacer rows and the trailing empty border cell.
		for len(fields) > 0 && fields[len(fields)-1] == "" {
			fields = fields[:len(fields)-1]
		}
		if len(fields) == 0 {
			continue
		}
		if labels == nil {
			if strings.Join(strings.Fields(strings.Join(fields, "|")), "") != "类别|外借册数|外借周期|续借次数|续借周期|预约册数|权限" {
				return "", core.NewFailure(core.ErrResponse)
			}
			labels = fields
			continue
		}
		var details []string
		switch {
		case len(fields) == len(labels) && !merged:
			for i, value := range fields[1:] {
				details = append(details, labels[i+1]+" "+value)
			}
		case len(fields) == 3 && merged:
			details = []string{fields[1], labels[6] + " " + fields[2]}
		default:
			return "", core.NewFailure(core.ErrResponse)
		}
		for _, v := range fields {
			if v == "" {
				return "", core.NewFailure(core.ErrResponse)
			}
		}
		lines = append(lines, fields[0]+"  "+strings.Join(details, "，"))
	}
	if len(lines) == 0 {
		return "", core.NewFailure(core.ErrResponse)
	}
	return strings.Join(lines, "\n"), nil
}

func (c *Client) LibraryBorrowing(ctx context.Context, q BorrowingQuery) (*BorrowingRules, string, error) {
	_, needle, err := shared.PageFilter(q.Query, 1)
	if err != nil {
		return nil, "", err
	}
	doc, err := c.HTML(ctx, librarySite+"content.shtml?id=1830")
	if err != nil {
		return nil, "", err
	}
	table := shared.FirstTag(doc, "table")
	if table == nil {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	limits, err := borrowingLimits(table)
	if err != nil {
		return nil, "", err
	}
	sections := []BorrowingSection{{Title: "借阅资格与凭证"}}
	inRules := false
	for n := range table.Parent.ChildNodes() {
		if n == table {
			sections = append(sections, BorrowingSection{Title: "借阅、预约权限", Text: limits})
			continue
		}
		if n.Type != html.ElementNode || n.Data != "p" {
			continue
		}
		text := shared.PlainTextNode(n, 1500)
		key := strings.Join(strings.Fields(text), "")
		if key == "" || strings.HasPrefix(key, "第二条") {
			continue
		}
		if strings.HasPrefix(key, "第三条") {
			inRules = true
			continue
		}
		if inRules {
			if m := ruleHeading.FindStringSubmatch(key); len(m) > 0 {
				sections = append(sections, BorrowingSection{Title: m[1]})
				continue
			}
			if len(sections) < 3 {
				return nil, "", core.NewFailure(core.ErrResponse)
			}
		}
		current := &sections[len(sections)-1]
		if current.Text != "" {
			current.Text += "\n"
		}
		current.Text += text
	}
	if !inRules || len(sections) < 3 {
		return nil, "", core.NewFailure(core.ErrResponse)
	}
	out := &BorrowingRules{URL: librarySite + "detail.shtml?id=1830&lang=zh-cn", Items: []BorrowingSection{}}
	needle = strings.ReplaceAll(needle, " ", "")
	for _, s := range sections {
		if s.Text == "" {
			return nil, "", core.NewFailure(core.ErrResponse)
		}
		key := strings.ReplaceAll(shared.NormalizeSearch(s.Title+"\n"+s.Text), " ", "")
		if strings.Contains(key, needle) {
			out.Items = append(out.Items, s)
		}
	}
	text := shared.FormatRows(out.Items, nil, func(s BorrowingSection) string { return s.Title + "\n" + s.Text })
	return out, text + "\n" + out.URL, nil
}
