package cli

import "testing"

func TestLecturesRejectsInvalidFlagsWithoutLeakingSecrets(t *testing.T) {
	checkInvalidFlags(t, [][]string{
		{"lectures", "list", "--since", "2026-02-29"},
		{"lectures", "read", "--id", "tg/20261201/32"},
	})
}
