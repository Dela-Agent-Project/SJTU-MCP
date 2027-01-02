//go:build darwin

package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func createSignedTestBundle(t *testing.T, parent, version string) (bundle, exe string) {
	t.Helper()
	bundle = filepath.Join(parent, "SJTU-MCP.app")
	contents := filepath.Join(bundle, "Contents")
	macos := filepath.Join(contents, "MacOS")
	if err := os.MkdirAll(macos, 0o755); err != nil {
		t.Fatal(err)
	}
	exe = filepath.Join(macos, AppName)
	// Copy a real Mach-O binary so codesign seals the bundle cleanly.
	srcExe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(srcExe)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, raw, 0o755); err != nil {
		t.Fatal(err)
	}
	plist := strings.ReplaceAll(bundleInfo, "VERSION", strings.TrimPrefix(version, "v"))
	plist = strings.Replace(plist, "</dict>", "  <key>SJTUReleaseVersion</key><string>"+version+"</string>\n</dict>", 1)
	if err := os.WriteFile(filepath.Join(contents, "Info.plist"), []byte(plist), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("/usr/bin/codesign", "--force", "--sign", "-", bundle).CombinedOutput(); err != nil {
		t.Fatalf("codesign failed: %v\n%s", err, string(out))
	}
	return bundle, exe
}

func TestAdoptApplicationsBundle(t *testing.T) {
	appsDir := t.TempDir()
	binDir := t.TempDir()
	if err := os.Chmod(binDir, 0o700); err != nil {
		t.Fatal(err)
	}
	origDirs := macApplicationsDirs
	macApplicationsDirs = func() []string { return []string{appsDir} }
	t.Cleanup(func() { macApplicationsDirs = origDirs })

	bundle, exe := createSignedTestBundle(t, appsDir, "1.3.6")
	realExe, err := filepath.EvalSymlinks(exe)
	if err != nil {
		t.Fatal(err)
	}
	if !isApplicationsBundle(bundle) || !writableApplicationsBundle(realExe) {
		t.Fatalf("expected %s to be recognized as a writable Applications bundle", bundle)
	}

	target := filepath.Join(binDir, AppName)
	store := DefaultStore()
	if err := store.installBundle(realExe, target, "1.3.6", false); err != nil {
		t.Fatalf("adoptApplicationsBundle failed: %v", err)
	}
	link, err := os.Readlink(target)
	if err != nil || link != realExe {
		t.Fatalf("target symlink = %q (%v), want %q", link, err, realExe)
	}
	if _, err := os.Lstat(filepath.Join(binDir, "SJTU-MCP.app")); !os.IsNotExist(err) {
		t.Fatalf("should not duplicate SJTU-MCP.app into bin dir: %v", err)
	}
	realBin, err := filepath.EvalSymlinks(binDir)
	if err != nil {
		t.Fatal(err)
	}
	if !isManagedInstalledPath(realBin, AppName, realExe) {
		t.Fatalf("expected adopted Applications bundle %q to be managed for auto-updates", realExe)
	}

	// Launching an older bundle elsewhere must not downgrade the adopted Applications link.
	otherDir := t.TempDir()
	_, oldExe := createSignedTestBundle(t, otherDir, "1.3.5")
	if err := store.installBundle(oldExe, target, "1.3.5", false); err != nil {
		t.Fatalf("older bundle should keep newer adopted link: %v", err)
	}
	if link, _ := os.Readlink(target); link != realExe {
		t.Fatalf("older bundle replaced link: got %q, want %q", link, realExe)
	}
}
