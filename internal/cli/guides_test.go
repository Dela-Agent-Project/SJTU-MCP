package cli

import "testing"

func TestGuidesRejectsInvalidFlagsWithoutLeakingSecrets(t *testing.T) {
	checkInvalidFlags(t, [][]string{
		{"guides", "search", "--topic", "app"},
		{"guides", "search", "--source", "secret-marker"},
		{"guides", "search", "--page", "0"},
		{"guides", "search", "--query", "--json"},
		{"guides", "search", "--category", "degree"},
		{"guides", "notes", "--source", "wiki"},
		{"guides", "notes", "--category", "secret-marker"},
		{"guides", "notes", "--page", "0"},
	})
}
