package cli

import "testing"

func TestSoftwareRejectsInvalidFlagsWithoutLeakingSecrets(t *testing.T) {
	checkInvalidFlags(t, [][]string{
		{"software", "list", "--query", "--json"},
		{"software", "list", "--id", "secret-marker"},
		{"software", "detail"},
		{"software", "detail", "--id", "https://secret-marker"},
	})
}
