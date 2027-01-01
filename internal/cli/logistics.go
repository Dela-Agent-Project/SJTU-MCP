package cli

import (
	"context"
	"io"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/logistics"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

func runLogisticsNotices(ctx context.Context, public shared.Public, rest []string, out io.Writer) error {
	client := &logistics.Client{Public: public}
	pf, page, err := parseListFlags(rest, "since", "before")
	if err != nil {
		return err
	}
	data, text, err := client.SearchLogisticsNotices(ctx, logistics.LogisticsQuery{Query: pf.values["query"], Since: pf.values["since"], Before: pf.values["before"], Page: optionalPage(page)})
	if err != nil {
		return err
	}
	return writeOut(out, pf.bools["json"], data, text)
}
