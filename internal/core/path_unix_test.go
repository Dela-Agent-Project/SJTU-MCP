//go:build !windows

package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRegisterShellPath(t *testing.T) {
	home := filepath.Join(t.TempDir(), "test home")
	t.Setenv("HOME", home)
	t.Setenv("ZDOTDIR", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("PATH", "/usr/bin:/bin")
	t.Setenv("SHELL", "/bin/bash")
	bin := filepath.Join(home, ".sjtu-mcp", "bin")
	if err := os.MkdirAll(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	login := filepath.Join(home, ".bash_login")
	if err := os.WriteFile(login, []byte("# existing profile"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, shell := range []string{"bash", "zsh", "fish"} {
		t.Setenv("SHELL", "/bin/"+shell)
		for range 2 {
			if err := registerUserPath(bin); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, name := range []string{".bash_login", ".bashrc", ".zshrc", ".config/fish/conf.d/sjtu-mcp.fish"} {
		body, err := os.ReadFile(filepath.Join(home, name))
		if err != nil || strings.Count(string(body), "# sjtu-mcp") != 1 {
			t.Fatalf("bad profile %q: %q, %v", name, body, err)
		}
	}
	if body, _ := os.ReadFile(login); !strings.HasPrefix(string(body), "# existing profile\n") {
		t.Fatal("existing profile was overwritten")
	}
	if _, err := os.Stat(filepath.Join(home, ".bash_profile")); !os.IsNotExist(err) {
		t.Fatal("created a profile that shadows .bash_login")
	}
	cmd := exec.Command("/bin/sh", "-c", `. "$HOME/.bash_login"; . "$HOME/.bashrc"; printf '%s' "$PATH"`)
	if out, err := cmd.CombinedOutput(); err != nil || string(out) != "/usr/bin:/bin:"+bin {
		t.Fatalf("sourcing both profiles: %q, %v", out, err)
	}
}

func TestRegisterShellPathSkipsSymlink(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("ZDOTDIR", "")
	t.Setenv("SHELL", "/bin/zsh")
	target := filepath.Join(home, "user-config")
	if err := os.Symlink(target, filepath.Join(home, ".zshrc")); err != nil {
		t.Fatal(err)
	}
	if err := registerUserPath(filepath.Join(home, ".sjtu-mcp", "bin")); err == nil {
		t.Fatal("accepted a symlinked shell profile")
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("followed a symlink")
	}
}
