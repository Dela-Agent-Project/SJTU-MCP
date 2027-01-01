package cli

import "testing"

func TestStudyRejectsInvalidFlagsWithoutLeakingSecrets(t *testing.T) {
	checkInvalidFlags(t, [][]string{
		{"study", "rooms", "--page", "-1"},
		{"study", "rooms", "--building", "上院\nsecret-marker"},
	})
}
