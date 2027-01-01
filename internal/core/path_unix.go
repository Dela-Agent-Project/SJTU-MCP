//go:build !windows

package core

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

func windowsProgramDir() (string, error) { return "", os.ErrInvalid }

func ConfigureWindowsInstall(remove bool) error { return os.ErrInvalid }

// Keep the snippet literal: no username or directory from the environment is
// interpolated into shell code. Login and interactive shells may source both files.
const shellPath = `# sjtu-mcp
case ":$PATH:" in
  *":$HOME/.sjtu-mcp/bin:"*) ;;
  *) export PATH="${PATH:+$PATH:}$HOME/.sjtu-mcp/bin" ;;
esac
`

const fishPath = `# sjtu-mcp
fish_add_path --append --path "$HOME/.sjtu-mcp/bin"
`

func registerUserPath(bin string) error {
	if slices.Contains(filepath.SplitList(os.Getenv("PATH")), bin) {
		return nil
	}
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) || strings.ContainsAny(home, ":\r\n") ||
		bin != filepath.Join(home, ".sjtu-mcp", "bin") {
		return os.ErrInvalid
	}
	shell := filepath.Base(os.Getenv("SHELL"))
	if shell == "." {
		shell = "bash"
		if runtime.GOOS == "darwin" {
			shell = "zsh"
		}
	}
	switch shell {
	case "zsh":
		dir := os.Getenv("ZDOTDIR")
		if dir == "" {
			dir = home
		}
		return appendProfile(filepath.Join(dir, ".zshrc"), shellPath)
	case "bash":
		if err := appendProfile(filepath.Join(home, ".bashrc"), shellPath); err != nil {
			return err
		}
		// Bash reads only the first existing login profile. Never shadow it.
		for _, name := range []string{".bash_profile", ".bash_login"} {
			file := filepath.Join(home, name)
			if _, err := os.Lstat(file); !errors.Is(err, os.ErrNotExist) {
				return appendProfile(file, shellPath)
			}
		}
		return appendProfile(filepath.Join(home, ".profile"), shellPath)
	case "sh", "dash", "ksh":
		return appendProfile(filepath.Join(home, ".profile"), shellPath)
	case "fish":
		dir := os.Getenv("XDG_CONFIG_HOME")
		if dir == "" {
			dir = filepath.Join(home, ".config")
		}
		return appendProfile(filepath.Join(dir, "fish", "conf.d", "sjtu-mcp.fish"), fishPath)
	default:
		return os.ErrInvalid
	}
}

func appendProfile(path, snippet string) error {
	if !filepath.IsAbs(path) {
		return os.ErrInvalid
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err == nil {
		if !info.Mode().IsRegular() {
			return os.ErrPermission
		}
		raw, err := os.ReadFile(path)
		if err != nil || strings.Contains(string(raw), snippet) {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	_, err = f.WriteString("\n" + snippet)
	return errors.Join(err, f.Close())
}
