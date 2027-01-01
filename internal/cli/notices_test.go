package cli

import "testing"

func TestNoticesRejectsInvalidFlagsWithoutLeakingSecrets(t *testing.T) {
	checkInvalidFlags(t, [][]string{
		{"news", "recent", "--days", "0"},
		{"news", "recent", "--days", "91"},
		{"news", "recent", "--page", "2"},
		{"news", "recent", "--query", "secret-marker", "--url", "secret-marker"},
	})
}
