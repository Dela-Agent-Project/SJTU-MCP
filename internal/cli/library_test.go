package cli

import "testing"

func TestLibraryRejectsInvalidFlagsWithoutLeakingSecrets(t *testing.T) {
	checkInvalidFlags(t, [][]string{
		{"library", "books"},
		{"library", "books", "--query", "x", "--page", "0"},
		{"library", "holdings", "--id", "secret-marker"},
		{"library", "holdings", "--url", "secret-marker"},
		{"library", "databases", "--id", "secret-marker"},
		{"library", "databases", "--page", "0"},
		{"library", "notices", "--page", "0"},
		{"library", "borrowing", "--reader", "secret-marker"},
		{"library", "borrowing", "--page", "1"},
		{"library", "hours", "--query", "secret-marker"},
	})
}
