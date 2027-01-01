package cli

import "testing"

func TestITRejectsInvalidFlagsWithoutLeakingSecrets(t *testing.T) {
	checkInvalidFlags(t, [][]string{
		{"it", "list", "--service", "secret-marker"},
		{"it", "read", "--id", "https://secret-marker"},
		{"it", "read", "--query", "secret-marker"},
		{"it", "list", "--id", "secret-marker"},
	})
}
