package core

import (
	_ "embed"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/mod/semver"
)

//go:embed Info.plist
var bundleInfo string

// MyGo swaps a whole .app on macOS. Keep the original command path for PATH
// and existing Agent configurations, pointing into the replaceable bundle.
const bundleCommand = "SJTU-MCP.app/Contents/MacOS/sjtu-mcp"

func (s *Store) installLegacyBundle(source, target, version string) error {
	bin := filepath.Dir(target)
	inside := filepath.Join(bin, bundleCommand)
	writeInfo := func(exe string) error {
		plist := strings.ReplaceAll(bundleInfo, "VERSION", strings.TrimPrefix(version, "v"))
		return atomicWriteFile(filepath.Join(filepath.Dir(filepath.Dir(exe)), "Info.plist"), []byte(plist))
	}
	if link, err := os.Readlink(target); err == nil {
		if link != bundleCommand {
			return errUnmanagedBinary
		}
		for dir := filepath.Dir(inside); dir != bin; dir = filepath.Dir(dir) {
			if info, err := os.Lstat(dir); err != nil || !info.IsDir() || info.Mode().Perm()&0o022 != 0 {
				return errUnmanagedBinary
			}
		}
		before, err := os.Lstat(inside)
		if err != nil {
			return errUnmanagedBinary
		}
		if err := s.installExecutable(source, inside, version); err != nil {
			return err
		}
		// A manual upgrade also needs current Finder version metadata.
		if after, err := os.Lstat(inside); err == nil && !os.SameFile(before, after) {
			return writeInfo(inside)
		}
		return nil
	}
	// Only migrate an older plain executable installed by us. Prepare the
	// bundle and symlink before atomically replacing the command.
	_, statErr := os.Lstat(target)
	migrating := !errors.Is(statErr, os.ErrNotExist)
	if migrating {
		old, _, err := installedVersion(target)
		if err != nil {
			return err
		}
		if semver.Compare(old, "v"+strings.TrimPrefix(version, "v")) > 0 {
			return nil
		}
	}
	bundle := filepath.Join(bin, "SJTU-MCP.app")
	if _, err := os.Lstat(bundle); !errors.Is(err, os.ErrNotExist) {
		return errUnmanagedBinary
	}
	stage, err := os.MkdirTemp(bin, ".install-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	exe := filepath.Join(stage, bundleCommand)
	if err := os.MkdirAll(filepath.Dir(exe), 0o700); err != nil {
		return err
	}
	if err := s.installExecutable(source, exe, version); err != nil {
		return err
	}
	if err := writeInfo(exe); err != nil {
		return err
	}
	link := filepath.Join(stage, AppName)
	if err := os.Symlink(bundleCommand, link); err != nil {
		return err
	}
	if err := os.Rename(filepath.Join(stage, "SJTU-MCP.app"), bundle); err != nil {
		return err
	}
	if err := os.Rename(link, target); err != nil {
		_ = os.Rename(bundle, filepath.Join(stage, "SJTU-MCP.app"))
		return err
	}
	if migrating {
		// Only the verified old command had a receipt outside the .app.
		_ = os.Remove(target + ".version")
	}
	return nil
}
