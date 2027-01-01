package cli

import "testing"

func TestHPCRejectsInvalidFlagsWithoutLeakingSecrets(t *testing.T) {
	checkInvalidFlags(t, [][]string{
		{"hpc", "search", "--topic", "secret-marker"},
		{"hpc", "search", "--source", "wiki"},
		{"hpc", "search", "--page", "0"},
	})
}
