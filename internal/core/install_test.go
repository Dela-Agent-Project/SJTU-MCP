package core

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestLocalInstallAndUpgrade(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("SJTU_MCP_HOME", "")
	source := filepath.Join(home, "SJTU 下载 (1)")
	bin := filepath.Join(home, ".sjtu-mcp", "bin")
	target := filepath.Join(bin, "sjtu-mcp")
	if runtime.GOOS == "windows" {
		target += ".exe"
	}
	write := func(file, contents string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(contents), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	registered := ""
	register := func(dir string) error {
		registered = dir
		return nil
	}
	run := func(version, data, want string) os.FileInfo {
		t.Helper()
		write(source, data)
		store := DefaultStore()
		registered = ""
		if err := store.installLocal(source, version, register); err != nil {
			t.Fatal(err)
		}
		spec := store.ServerCommand()
		if spec.Command != target || len(spec.Args) != 1 || spec.Args[0] != "mcp" || registered != bin {
			t.Fatalf("command=%+v, registered=%q, want %s", spec, registered, target)
		}
		if got, err := os.ReadFile(target); err != nil || string(got) != want {
			t.Fatalf("installed %q, want %q (%v)", got, want, err)
		}
		info, err := os.Stat(target)
		if err != nil {
			t.Fatal(err)
		}
		return info
	}
	first := run("0.9.0", "old", "old")
	if !os.SameFile(first, run("0.9.0", "old", "old")) {
		t.Fatal("second launch replaced an identical executable")
	}
	run("0.10.0", "new", "new")
	run("0.9.0", "old", "new")
	run("0.10.0", "rebuilt", "rebuilt")

	write(target, "user copy")
	registered = ""
	err := DefaultStore().installLocal(source, "1.0.0", register)
	if !errors.Is(err, errUnmanagedBinary) || registered != "" {
		t.Fatalf("foreign file was accepted: %v, PATH=%s", err, registered)
	}
	if got, _ := os.ReadFile(target); string(got) != "user copy" {
		t.Fatal("changed a user-modified executable")
	}
}

func TestIsolatedInstallAndPathFailure(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("SJTU_MCP_HOME", "")
	source := filepath.Join(home, "download")
	if err := os.WriteFile(source, []byte("package"), 0o700); err != nil {
		t.Fatal(err)
	}
	store := DefaultStore()
	err := store.installLocal(source, "1.0.0", func(string) error { return os.ErrPermission })
	if !errors.Is(err, os.ErrPermission) || filepath.Dir(store.ServerCommand().Command) != filepath.Join(home, ".sjtu-mcp", "bin") {
		t.Fatalf("failed PATH registration lost the installed command: %v", err)
	}
	custom := t.TempDir()
	t.Setenv("SJTU_MCP_HOME", custom)
	store = DefaultStore()
	if err := store.installLocal(source, "1.0.0", func(string) error {
		t.Fatal("custom data home must not modify the user PATH")
		return nil
	}); err != nil || filepath.Dir(store.ServerCommand().Command) != filepath.Join(custom, "bin") {
		t.Fatalf("custom install: %v, %+v", err, store.ServerCommand())
	}
}

func TestLocalInstallRefusesUnmanagedTarget(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "bin")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	name := "sjtu-mcp"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	target := filepath.Join(dir, name)
	if err := os.WriteFile(target, []byte("unrelated"), 0o600); err != nil {
		t.Fatal(err)
	}
	store := &Store{HomeDir: home}
	store.InstallLocal()
	if got, _ := os.ReadFile(target); string(got) != "unrelated" || store.InstallWarning == "" ||
		store.ServerCommand().Command != currentExecutable() {
		t.Fatalf("unsafe fallback for an occupied path: %q, %q", got, store.InstallWarning)
	}
}
