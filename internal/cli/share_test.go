package cli

import (
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
)

func TestShareCommands(t *testing.T) {
	c := services.NewClient(&core.Store{HomeDir: t.TempDir()})
	for _, tc := range []struct {
		args  string
		login bool
	}{
		{"points --json", true}, {"points --page 2", false}, {"mine", false}, {"mine --kind purchases --page 1", true}, {"mine --kind uploads", true},
		{"mine --kind uploads --limit 6", false}, {"mine --kind purchases --type bonus", false}, {"mine --kind point_logs --type materials --limit 5", true},
		{"mine --kind uploads --page 0", false}, {"mine --kind point_logs --limit 0", false}, {"mine --kind point_logs --type invalid", false},
		{"courses --query 微积分", true}, {"materials --course 33 --class 44 --page 3", true}, {"materials --course 33 --unarchived", true},
		{"courses", false}, {"materials --course 1 --class 4 --unarchived", false}, {"courses --query 数学 --page 2", false}, {"materials --course 0", false},
		{"feedback --id 1", true}, {"feedback --id 1 --comment-id 8 --page 2 --json", true},
		{"feedback --id 1 --comment-id 0", false}, {"feedback --id 0", false}, {"feedback --id 1 --page -1", false},
		{"download --id 1", true}, {"download --id 1 --output ~/Downloads", true}, {"download --id 1 --points 2", false}, {"download --id 0", false},
		{"purchase --id 1 --points 0", true}, {"purchase --id 1 --points 3", true}, {"purchase --id 1", true},
		{"purchase --id 1 --output course", false}, {"feedback --id 1 --points 0", false},
		{"purchase --id 1 --points -1", false}, {"purchase --id 1 --points 1 --yes", false},
	} {
		code, out, stderr := runTestCLI(t, c, strings.Fields("share "+tc.args)...)
		if code == 0 || strings.Contains(out+stderr, "login share") != tc.login {
			t.Fatal(tc, code, out, stderr)
		}
	}
}
