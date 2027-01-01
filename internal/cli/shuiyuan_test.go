package cli

import "testing"

func TestShuiyuanRejectsInvalidFlagsWithoutLeakingSecrets(t *testing.T) {
	checkInvalidFlags(t, [][]string{
		{"shuiyuan", "tags", "--limit", "51"},
		{"shuiyuan", "topics", "--tag", "secret-marker", "--category", "1"},
		{"shuiyuan", "topics", "--tag", "../secret-marker"},
		{"shuiyuan", "bookmarks", "--username", "secret-marker"},
		{"shuiyuan", "bookmarks", "--page", "0"},
		{"shuiyuan", "notifications", "--unread", "--limit", "31"},
		{"shuiyuan", "notifications", "--mark-read"},
	})
}
