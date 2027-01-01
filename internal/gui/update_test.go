package gui

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
)

func TestUpdaterRequiresCheckedLocalOffer(t *testing.T) {
	api := newTestAPI(t, nil, "settings")
	defer api.stopUpdate()
	if api.Meta().AutoUpdate {
		t.Fatal("unmanaged test executable opted into updates")
	}
	if info := api.InstallUpdate(t.Context()); info.Installed || info.CanInstall || info.Available {
		t.Fatalf("unexpected update without an offer: %+v", info)
	}
	if err := api.RestartUpdated(); !core.IsFailureCode(err, core.ErrUsage) {
		t.Fatalf("relaunch without update: %v", err)
	}
}

// scripts/test-updates.mjs builds this test executable with MyGo's real
// production flags, a disposable key, and a loopback feed for each host OS.
func TestMyGoUpdate(t *testing.T) {
	scenario := os.Getenv("SJTU_MCP_UPDATE_TEST")
	if scenario == "" {
		if mygo.Updater.Enabled() {
			t.Fatal("ordinary development builds should not enable self-updates")
		}
		return
	}
	home := os.Getenv("SJTU_MCP_HOME")
	if !filepath.IsAbs(home) || core.Version != "1.0.0" || mygo.IsDev() || !mygo.App.IsPackaged() {
		t.Fatal("expected an isolated release build")
	}
	mygo.App.SetPath(mygo.PathUserData, filepath.Join(home, "userdata"))
	mygo.App.SetVersion(core.Version)
	store := &core.Store{HomeDir: home, Keyring: &memKeyring{}}
	store.InstallLocal()
	if store.InstallWarning != "" {
		t.Fatal(store.InstallWarning)
	}
	path, running := store.InstalledGUI()
	if path == "" || running != (scenario != "download") {
		t.Fatalf("invalid installed path %q (running=%t)", path, running)
	}
	if scenario == "download" || scenario == "window" {
		// In the window scenario the real startup script drives installation
		// in TestMain, which owns the OS main thread.
		return
	}
	api := NewAPI(services.NewClient(store), "settings")
	defer api.stopUpdate()
	if !api.Meta().AutoUpdate {
		t.Fatal("signed managed release cannot update")
	}
	ctx := context.Background()
	offer := api.CheckUpdate(ctx)
	if scenario == "old" {
		if offer.Available || offer.CanInstall || offer.LatestVersion != core.Version {
			t.Fatalf("offered a downgrade: %+v", offer)
		}
		return
	}
	if !offer.Available || !offer.CanInstall {
		t.Fatalf("no MyGo offer: %+v", offer)
	}
	res := api.InstallUpdate(ctx)
	if scenario == "success" {
		if !res.Installed || res.CanInstall || res.LatestVersion != "1.0.1" {
			t.Fatalf("install failed: %+v", res)
		}
		if again := api.CheckUpdate(ctx); again != res || api.InstallUpdate(ctx) != res {
			t.Fatal("pending restart must not reinstall")
		}
		return
	}
	if res.Installed || res.CanInstall || res.DownloadURL != WebsiteURL {
		t.Fatalf("expected a manual fallback for %s: %+v", scenario, res)
	}
	if _, ok := store.InstalledGUI(); !ok {
		t.Fatal("invalid update changed the installed binary or its receipt")
	}
}
