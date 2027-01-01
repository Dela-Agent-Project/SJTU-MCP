package cli

import "testing"

func TestGraduateRejectsInvalidFlagsWithoutLeakingSecrets(t *testing.T) {
	checkInvalidFlags(t, [][]string{
		{"graduate", "list", "--category", "secret-marker"},
		{"graduate", "list", "--page", "0"},
		{"graduate", "read", "--id", "../secret-marker"},
		{"graduate", "read", "--id", "Z3MzODU5", "--download"},
		{"graduate", "forms", "--page", "0"},
		{"graduate", "forms", "--category", "secret-marker"},
		{"graduate", "forms", "--topic", "secret-marker"},
	})
}
