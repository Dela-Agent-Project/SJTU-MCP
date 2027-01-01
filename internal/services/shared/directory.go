package shared

import "strings"

// DirectoryEntry is a campus link. Only the local directory groups links by category.
type DirectoryEntry struct {
	Name     string `json:"name"`
	URL      string `json:"url"`
	Category string `json:"category,omitempty"`
}

func FormatDirectory(items []DirectoryEntry) string {
	if len(items) == 0 {
		return "未找到匹配的服务。留空关键词可查看全部入口。"
	}
	lines := make([]string, 0, len(items))
	var category string
	for _, item := range items {
		if len(items) > 1 && item.Category != "" && item.Category != category {
			category = item.Category
			if len(lines) > 0 {
				lines = append(lines, "")
			}
			lines = append(lines, "【"+category+"】")
		}
		lines = append(lines, item.Name+"  "+item.URL)
	}
	return strings.Join(lines, "\n")
}
