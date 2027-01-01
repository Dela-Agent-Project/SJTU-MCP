package cli

import "testing"

func TestDiningRejectsInvalidFlagsWithoutLeakingSecrets(t *testing.T) {
	checkInvalidFlags(t, [][]string{
		{"dining", "list", "--id", "1"},
		{"dining", "guide", "--id", "1"},
		{"dining", "guide", "--campus", "校区"},
		{"dining", "guide", "--query", "secret-marker", "extra"},
		{"dining", "index", "--id", "-1"},
		{"dining", "index", "--id", "secret-marker"},
		{"dining", "compare", "--id", "200"},
		{"dining", "compare", "--ids", "200"},
		{"dining", "compare", "--ids", "200,200"},
		{"dining", "compare", "--ids", "200,secret-marker"},
		{"dining", "compare", "--ids", "200,,700"},
		{"dining", "compare", "--ids", "100,200,300,400,500"},
	})
}
