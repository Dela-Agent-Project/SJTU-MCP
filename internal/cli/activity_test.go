package cli

import (
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
)

func TestActivityCommands(t *testing.T) {
	c := services.NewClient(&core.Store{HomeDir: t.TempDir()})
	for _, args := range [][]string{{"types"}, {"list", "--hot", "--type", "2"}, {"list", "--page", "2", "--available", "--query", "讲座"}, {"detail", "--id", "1"}} {
		code, out, stderr := runTestCLI(t, c, append([]string{"activity"}, args...)...)
		if code == 0 || !strings.Contains(out+stderr, "login activity") {
			t.Fatal(args, code, out, stderr)
		}
	}
	for _, args := range [][]string{{"types", "--query", "讲座"}, {"list", "--page", "0"}, {"list", "--type", "-1"}, {"list", "--hot", "--available"}, {"detail"}, {"detail", "--id", "1", "--hot"}, {"signup", "--id", "3"}} {
		if code, out, stderr := runTestCLI(t, c, append([]string{"activity"}, args...)...); code == 0 || strings.Contains(out+stderr, "login activity") {
			t.Fatal(args, code, out, stderr)
		}
	}
}
