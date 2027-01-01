package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
)

func TestWJCommands(t *testing.T) {
	svc := services.NewClient(&core.Store{HomeDir: t.TempDir()})
	const draft = `{"title":"报名","questions":[{"kind":"text","title":"备注"}]}`
	for _, input := range []string{draft, draft + draft, `{"publish":true,"title":"报名","questions":[{"kind":"text","title":"备注"}]}`} {
		var out bytes.Buffer
		code := Run(t.Context(), svc, []string{"wj", "preview", "--stdin", "--json"}, &IO{Stdin: strings.NewReader(input), Stdout: &out})
		if (code == 0) != (input == draft) || (code == 0 && !strings.Contains(out.String(), `"localOnly":true`)) {
			t.Fatal(code, out.String())
		}
	}
	for _, args := range [][]string{{"wj", "get", "--id", "0"}, {"wj", "list", "--id", "1"}, {"wj", "preview"}, {"wj", "publish"}, {"wj", "publish", "--id", "3", "--confirm-publish"}, {"wj", "review", "--id", "1", "--revision", "bad"}, {"wj", "create", "--stdin", "--confirm-create"}} {
		if code, _, _ := runTestCLI(t, svc, args...); code == 0 {
			t.Fatal(args)
		}
	}
	for _, args := range [][]string{
		{"wj", "publish", "--id", "3", "--revision=", "--json"},
		{"wj", "publish", "--id", "3", "--revision", "", "--json"},
	} {
		if code, out, _ := runTestCLI(t, svc, args...); code != 1 || !strings.Contains(out, `"code":"usage"`) {
			t.Fatal(args, code, out)
		}
	}
	for _, args := range [][]string{
		{"wj", "create", "--stdin", "--json"}, {"wj", "publish", "--id", "3", "--json"},
	} {
		var out bytes.Buffer
		if code := Run(t.Context(), svc, args, &IO{Stdin: strings.NewReader(draft), Stdout: &out}); code != 1 || !strings.Contains(out.String(), "signed_out") {
			t.Fatal(args, code, out.String())
		}
	}
	if code, out, _ := runTestCLI(t, svc, "wj", "list", "--json"); code != 1 || !strings.Contains(out, "signed_out") {
		t.Fatal(code, out)
	}
}
