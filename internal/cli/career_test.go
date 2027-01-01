package cli

import "testing"

func TestCareerRejectsInvalidFlagsWithoutLeakingSecrets(t *testing.T) {
	checkInvalidFlags(t, [][]string{
		{"career", "events", "--kind", "fair", "--when", "today"},
		{"career", "events", "--when", "2026-02-29"},
		{"career", "events", "--page", "0"},
		{"career", "jobs", "--kind", "online"},
		{"career", "jobs", "--when", "today"},
		{"career", "job", "--id", "../123"},
		{"career", "job", "--id", "123", "--query", "secret-marker"},
		{"career", "events", "--role", "secret-marker"},
	})
}
