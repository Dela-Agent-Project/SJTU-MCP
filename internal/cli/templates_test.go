package cli

import "testing"

func TestTemplatesRejectsInvalidFlagsWithoutLeakingSecrets(t *testing.T) {
	checkInvalidFlags(t, [][]string{
		{"templates", "search", "--category", "secret-marker"},
		{"templates", "search", "--source", "secret-marker"},
		{"templates", "search", "--page", "0"},
		{"templates", "search", "--download"},
	})
}
