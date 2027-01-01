// Package campuslife contains requests and campus filters used by multiple services.
package campuslife

import (
	"context"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

const Site = "https://campuslife.sjtu.edu.cn"

func Filter(campus, query string) (string, string, error) {
	var err error
	if campus != "" {
		campus, err = shared.ValidateKeyword(strings.TrimSuffix(strings.TrimSpace(campus), "校区"))
		if err != nil {
			return "", "", err
		}
	}
	if query != "" {
		query, err = shared.ValidateKeyword(query)
		if err != nil {
			return "", "", err
		}
	}
	return campus, shared.NormalizeSearch(query), nil
}

// Campus Life localizes names and rejects HTML-only requests with HTTP 406.
func Get(ctx context.Context, public shared.Public, path string) ([]byte, error) {
	return public.GetJSON(ctx, Site+"/api/"+path, "zh-CN")
}
