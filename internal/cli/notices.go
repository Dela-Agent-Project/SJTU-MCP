package cli

import (
	"context"
	"io"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/notices"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

func runRecentNotices(ctx context.Context, public shared.Public, rest []string, out io.Writer) error {
	client := &notices.Client{Public: public}
	pf, err := parseStrictFlags(rest, map[string]bool{"query": true, "days": true}, map[string]bool{"json": true})
	if err != nil || len(pf.positionals) > 0 {
		return core.NewFailure(core.ErrUsage)
	}
	days, err := intFlag(pf.values, "days")
	if err != nil {
		return err
	}
	q := notices.RecentNoticesQuery{Query: pf.values["query"]}
	if days > 0 {
		q.Days = &days
	}
	data, text, err := client.ListRecentNotices(ctx, q)
	if err != nil {
		return err
	}
	return writeOut(out, pf.bools["json"], data, text)
}
