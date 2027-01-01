package cli

import "testing"

func TestCurriculumRejectsInvalidFlagsWithoutLeakingSecrets(t *testing.T) {
	checkInvalidFlags(t, [][]string{
		{"curriculum", "list", "--page", "0"},
		{"curriculum", "list", "--cohort", "2026-2027"},
		{"curriculum", "list", "--id", "secret-marker"},
		{"curriculum", "detail", "--id", "../me"},
		{"curriculum", "detail", "--id", "4E34A4CBEA26FFC1E065F8163EE1DCCC", "--page", "1"},
		{"curriculum", "courses", "--id", "4E34A4CBEA26FFC1E065F8163EE1DCCC", "--scope", "registered"},
		{"curriculum", "courses", "--query", "secret-marker"},
		{"curriculum", "minors", "--cohort", "all"},
		{"curriculum", "minors", "--code", "FX073"},
		{"curriculum", "minor", "--code", "FX073"},
		{"curriculum", "minor", "--cohort", "2025", "--code", "../secret-marker"},
		{"curriculum", "minor", "--cohort", "2025", "--code", "FX073", "--query", "secret-marker"},
	})
}
