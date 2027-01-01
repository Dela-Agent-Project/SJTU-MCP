package cli

import "testing"

func TestLogisticsRejectsInvalidFlagsWithoutLeakingSecrets(t *testing.T) {
	checkInvalidFlags(t, [][]string{
		{"news", "logistics", "--page", "0"},
		{"news", "logistics", "--since", "2026-02-30"},
		{"news", "logistics", "--since", "2026-09-10", "--before", "2026-09-01"},
		{"news", "logistics", "--query", "secret-marker", "--category", "notices"},
	})
}
