package cli

import "testing"

func TestNewsRejectsInvalidFlagsWithoutLeakingSecrets(t *testing.T) {
	checkInvalidFlags(t, [][]string{
		{"news", "list", "--category", "secret-marker"},
		{"news", "list", "--page", "-1"},
		{"news", "read", "--id", "https://secret-marker/"},
	})
}
