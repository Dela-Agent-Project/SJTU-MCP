package cli

import "testing"

func TestMailRejectsInvalidFlagsWithoutLeakingSecrets(t *testing.T) {
	checkInvalidFlags(t, [][]string{
		{"mail", "search", "--limit", "51"},
		{"mail", "count", "--limit", "1"},
		{"mail", "count", "--page", "1"},
		{"mail", "count", "--before", "0001-01-01"},
		{"mail", "search", "--since", "0001-01-01"},
		{"mail", "count", "--since", "0000-10-15"},
		{"mail", "count", "--flagged", "--since", "2027-01-01", "--before", "2027-01-01"},
		{"mail", "download", "--id", "1-0123456789abcdef", "--part", "../../x"},
		{"mail", "download", "--id", "1-0123456789abcdef", "--part", "1.2", "--path", "secret-marker"},
	})
}
