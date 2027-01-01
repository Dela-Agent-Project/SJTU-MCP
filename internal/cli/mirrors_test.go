package cli

import "testing"

func TestMirrorsRejectsInvalidFlagsWithoutLeakingSecrets(t *testing.T) {
	checkInvalidFlags(t, [][]string{
		{"mirrors", "list", "--page", "0"},
		{"mirrors", "list", "--server", "secret-marker"},
		{"mirrors", "list", "--query", "--page", "2"},
	})
}
