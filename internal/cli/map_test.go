package cli

import "testing"

func TestMapRejectsInvalidFlagsWithoutLeakingSecrets(t *testing.T) {
	checkInvalidFlags(t, [][]string{
		{"map", "search", "--query", "secret-marker", "--campus", "未知校区"},
		{"map", "place", "--id", "1e9"},
	})
}
