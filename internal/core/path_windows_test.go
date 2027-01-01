package core

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func TestLockedWindowsUpgradeUsesVerifiedPath(t *testing.T) {
	home := t.TempDir()
	source := filepath.Join(home, "download.exe")
	if err := os.WriteFile(source, []byte("old"), 0o700); err != nil {
		t.Fatal(err)
	}
	store := &Store{HomeDir: home}
	if err := store.installLocal(source, "0.0.1", nil); err != nil {
		t.Fatal(err)
	}
	installed := store.ServerCommand().Command
	path, err := windows.UTF16PtrFromString(installed)
	if err != nil {
		t.Fatal(err)
	}
	handle, err := windows.CreateFile(path, windows.GENERIC_READ, windows.FILE_SHARE_READ,
		nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(handle)
	upgrade := &Store{HomeDir: home}
	upgrade.InstallLocal()
	if upgrade.ServerCommand().Command != installed || upgrade.InstallWarning == "" {
		t.Fatalf("expected installed path with warning: %+v %q", upgrade.ServerCommand(), upgrade.InstallWarning)
	}
	if data, err := os.ReadFile(installed); err != nil || string(data) != "old" {
		t.Fatalf("locked copy changed: %q %v", data, err)
	}
}

func TestRemoveWindowsPath(t *testing.T) {
	const bin = `D:\交大 工具\SJTU-MCP`
	const before = `%USERPROFILE%\dev;"D:\Apps;trials";;C:\Go\bin`
	for _, tc := range []struct{ raw, want string }{
		{bin, ""},
		{bin + ";" + before, before},
		{before + ";" + bin, before},
		{before + ";" + bin + ";Z:", before + ";Z:"},
		{bin + ";" + bin, bin},
		{bin + "-other", bin + "-other"},
		{`"` + bin + `"`, `"` + bin + `"`},
		{`"C:\Tools;` + bin + `";D:\bin`, `"C:\Tools;` + bin + `";D:\bin`},
		{before, before},
	} {
		if got := removeWindowsPath(tc.raw, bin); got != tc.want {
			t.Errorf("remove from %q: %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestAppendWindowsPath(t *testing.T) {
	t.Setenv("USERPROFILE", `C:\Users\Test User`)
	const bin = `C:\Users\Test User\.sjtu-mcp\bin`
	const old = `%USERPROFILE%\dev;"D:\Apps;trials";C:\Go\bin`
	const expanded = `%USERPROFILE%\.sjtu-mcp\bin`
	for _, tc := range []struct {
		raw, want string
		kind      uint32
	}{
		{"", bin, registry.SZ},
		{old, old + ";" + bin, registry.EXPAND_SZ},
		{old + ";", old + ";" + bin, registry.SZ},
		{expanded, expanded, registry.EXPAND_SZ},
		{expanded, expanded + ";" + bin, registry.SZ},
		{`"c:\users\TEST USER\.sjtu-mcp\BIN\";D:\Apps`, `"c:\users\TEST USER\.sjtu-mcp\BIN\";D:\Apps`, registry.SZ},
	} {
		got, err := appendWindowsPath(tc.raw, bin, tc.kind)
		if err != nil || got != tc.want {
			t.Fatalf("append %q: %q, want %q (%v)", tc.raw, got, tc.want, err)
		}
		if twice, err := appendWindowsPath(got, bin, tc.kind); err != nil || twice != got {
			t.Fatalf("duplicate PATH registration: %q, %v", twice, err)
		}
	}
	for _, invalid := range []string{`relative`, `C:\A;D:\B`, `C:\%var%\bin`} {
		if got, err := appendWindowsPath(old, invalid, registry.SZ); err == nil || got != old {
			t.Fatalf("accepted %q", invalid)
		}
	}
	if got, err := appendWindowsPath(old, bin, registry.BINARY); err == nil || got != old {
		t.Fatalf("unexpected registry type changed: %q, %v", got, err)
	}
}
