package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestApprovalBoundToRequest(t *testing.T) {
	t.Setenv("SJTU_MCP_CONFIRM_MODE", "code")
	ctx := t.Context()
	store := &Store{HomeDir: t.TempDir(), Keyring: newMemKeyring()}
	if e := store.SaveToken(ctx, ServiceCanvas, "test"); e != nil {
		t.Fatal(e)
	}
	snap, e := store.approvalSession(ctx, ServiceCanvas)
	if e != nil {
		t.Fatal(e)
	}
	submit := func(body string) error { return store.Approve(ctx, ServiceCanvas, snap.env.ID, "submit", body) }
	if e := submit("private draft"); !IsFailureCode(e, ErrTerminal) {
		t.Fatal(e)
	}
	files, e := filepath.Glob(filepath.Join(store.HomeDir, "approvals", "*.pending"))
	if e != nil || len(files) != 1 {
		t.Fatal(e)
	}
	id := strings.TrimSuffix(filepath.Base(files[0]), ".pending")
	raw, e := os.ReadFile(files[0])
	if e != nil || strings.Contains(string(raw), "private draft") {
		t.Fatal("pending not protected")
	}
	if e := store.confirmPending(ctx, id, func(summary string) bool { return strings.Contains(summary, "private draft") }); e != nil {
		t.Fatal(e)
	}
	if e := submit("changed"); !IsFailureCode(e, ErrTerminal) {
		t.Fatal("approved different operation")
	}
	if e := submit("private draft"); e != nil {
		t.Fatal(e)
	}
	if e := submit("private draft"); !IsFailureCode(e, ErrTerminal) {
		t.Fatal("approval reused")
	}
}
