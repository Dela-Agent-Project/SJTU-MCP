package cli

import (
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/directory"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

func runDirectoryCommand(args []string, streams IO) error {
	pf, err := parseStrictFlags(args, nil, map[string]bool{"json": true, "help": true})
	if err != nil {
		return err
	}
	if pf.bools["help"] {
		h := HelpText()
		return writeOut(streams.Stdout, pf.bools["json"], map[string]string{"help": h}, h)
	}
	found := directory.SearchDirectory(strings.Join(pf.positionals, " "))
	return writeOut(streams.Stdout, pf.bools["json"], map[string]any{"services": found}, shared.FormatDirectory(found))
}
