package shared

import (
	"fmt"
	"regexp"
	"time"
)

var newsDate = regexp.MustCompile(`[0-9]{4}年[0-9]{1,2}月[0-9]{1,2}日|[0-9]{4}\.[0-9]{1,2}\.[0-9]{1,2}`)

type NewsItem struct {
	ID          string           `json:"id"`
	Title       string           `json:"title"`
	Date        string           `json:"date,omitempty"`
	URL         string           `json:"url"`
	Body        string           `json:"body,omitempty"`
	Attachments []DirectoryEntry `json:"attachments,omitempty"`
}

type NewsPage struct {
	Category string     `json:"category"`
	URL      string     `json:"url"`
	Page     int        `json:"page"`
	NextPage *int       `json:"nextPage,omitempty"`
	Items    []NewsItem `json:"items"`
}

func PublishedDate(s string) string {
	for _, layout := range []string{"2006年1月2日", "2006.1.2"} {
		if t, err := time.Parse(layout, newsDate.FindString(s)); err == nil {
			return t.Format(time.DateOnly)
		}
	}
	return ""
}

func (out *NewsPage) Text() string {
	return FormatRows(out.Items, out.NextPage, func(it NewsItem) string {
		return fmt.Sprintf("%s  %s  [%s]\n%s", it.Date, it.Title, it.ID, it.URL)
	})
}
