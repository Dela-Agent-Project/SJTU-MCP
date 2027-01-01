package cli

import "testing"

func TestGatesRejectsInvalidFlagsWithoutLeakingSecrets(t *testing.T) {
	checkInvalidFlags(t, [][]string{
		{"gates", "list", "--id", "secret-marker"},
		{"gates", "list", "--campus", "校区"},
	})
}
