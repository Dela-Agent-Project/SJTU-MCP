package cli

import "testing"

func TestSportsRejectsInvalidFlagsWithoutLeakingSecrets(t *testing.T) {
	checkInvalidFlags(t, [][]string{
		{"sports", "types", "--sport", "secret-marker"},
		{"sports", "list", "--mode", "secret-marker"},
		{"sports", "list", "--query="},
		{"sports", "list", "--book"},
	})
}
