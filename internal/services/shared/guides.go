package shared

import (
	"fmt"
	"strings"
)

type StudentGuide struct {
	Source  string `json:"source"`
	Section string `json:"section,omitempty"`
	Title   string `json:"title"`
	URL     string `json:"url"`
}

type StudentGuidesPage struct {
	Items    []StudentGuide `json:"items"`
	Page     int            `json:"page"`
	Total    int            `json:"total"`
	NextPage *int           `json:"nextPage,omitempty"`
	Note     string         `json:"note"`
}

func (item StudentGuide) Matches(terms []string) bool {
	label := NormalizeSearch(item.Section + " " + item.Title)
	for _, term := range terms {
		if !strings.Contains(label, term) {
			return false
		}
	}
	return true
}

func (out *StudentGuidesPage) FilterGuides(items []StudentGuide, terms []string) (*StudentGuidesPage, string, error) {
	const size = 15
	start := (out.Page - 1) * size
	for _, item := range items {
		if !item.Matches(terms) {
			continue
		}
		if out.Total >= start && len(out.Items) < size {
			out.Items = append(out.Items, item)
		}
		out.Total++
	}
	if out.Total > start+size {
		out.NextPage = new(out.Page + 1)
	}
	text := FormatRows(out.Items, out.NextPage, func(it StudentGuide) string {
		return strings.TrimSpace(it.Source+"  "+it.Section) + " · " + it.Title + "\n" + it.URL
	})
	if len(out.Items) == 0 && out.Total > 0 {
		text = "页码超出范围，请查看前面的页码。"
	}
	return out, fmt.Sprintf("共 %d 项  %s\n%s", out.Total, out.Note, text), nil
}
