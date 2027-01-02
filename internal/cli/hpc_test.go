package cli

import "testing"

func TestHPCRejectsInvalidFlagsWithoutLeakingSecrets(t *testing.T) {
	checkInvalidFlags(t, [][]string{
		{"hpc", "partitions", "--query="},
		{"hpc", "partitions", "--page", "1"},
		{"hpc", "partitions", "--host", "secret-marker"},
		{"hpc", "search", "--topic", "secret-marker"},
		{"hpc", "search", "--source", "wiki"},
		{"hpc", "search", "--page", "0"},
	})
}
