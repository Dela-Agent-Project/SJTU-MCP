package account

import (
	"context"
	"os"
	"testing"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

func TestSaveDownloadCannotOverwriteOrEscape(t *testing.T) {
	c := &Session{Store: &core.Store{HomeDir: t.TempDir()}}
	path, err := c.SaveDownload(t.Context(), "one.ics", []byte("first"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"one.ics", "../other.ics", `..\other.ics`, "x:y"} {
		if _, err := c.SaveDownload(t.Context(), name, []byte("second")); !core.IsFailureCode(err, core.ErrDownload) {
			t.Fatal(name, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.SaveDownload(ctx, "cancel.ics", []byte("other")); !core.IsFailureCode(err, core.ErrInterrupted) {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "first" {
		t.Fatal(string(data), err)
	}
}
