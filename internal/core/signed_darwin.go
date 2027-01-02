package core

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/mod/semver"
	"golang.org/x/sys/unix"
)

func bundleFor(exe string) string {
	dir := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
	if !strings.HasSuffix(dir, ".app") || exe != filepath.Join(dir, "Contents", "MacOS", AppName) {
		return ""
	}
	if _, err := os.Lstat(filepath.Join(dir, "Contents", "_CodeSignature", "CodeResources")); errors.Is(err, os.ErrNotExist) {
		return ""
	}
	return dir
}

var macApplicationsDirs = func() []string {
	dirs := []string{"/Applications"}
	if home, err := os.UserHomeDir(); err == nil && filepath.IsAbs(home) {
		dirs = append(dirs, filepath.Join(home, "Applications"))
	}
	return dirs
}

func isApplicationsBundle(dir string) bool {
	if dir == "" || filepath.Base(dir) != "SJTU-MCP.app" {
		return false
	}
	parent := filepath.Dir(dir)
	if resolved, err := filepath.EvalSymlinks(parent); err == nil {
		parent = resolved
	}
	for _, root := range macApplicationsDirs() {
		if resolved, err := filepath.EvalSymlinks(root); err == nil {
			root = resolved
		}
		if parent == root {
			return true
		}
	}
	return false
}

func writableApplicationsBundle(exe string) bool {
	dir := bundleFor(exe)
	if !isApplicationsBundle(dir) {
		return false
	}
	return unix.Access(filepath.Dir(dir), unix.W_OK) == nil && unix.Access(dir, unix.W_OK) == nil
}

func isManagedInstalledPath(realBin, _, resolved string) bool {
	return resolved == filepath.Join(realBin, bundleCommand) || writableApplicationsBundle(resolved)
}

// A sealed bundle cannot contain a mutable executable digest. Check its
// signature and read the version covered by that signature instead.
func installedVersion(exe string) (string, string, error) {
	return bundleVersion(exe, true)
}

func bundleVersion(exe string, checkPerms bool) (string, string, error) {
	dir := bundleFor(exe)
	if dir == "" {
		return installedFileVersion(exe)
	}
	forbiddenPerm := os.FileMode(0o022)
	if isApplicationsBundle(dir) {
		forbiddenPerm = 0o002
	}
	for _, p := range []string{dir, filepath.Join(dir, "Contents"), filepath.Dir(exe), exe} {
		info, err := os.Lstat(p)
		if err != nil || info.Mode()&os.ModeSymlink != 0 || (checkPerms && info.Mode().Perm()&forbiddenPerm != 0) {
			return "", "", errUnmanagedBinary
		}
	}
	if err := exec.Command("/usr/bin/codesign", "--verify", "--strict", `-R=identifier "me.changyo.sjtumcp"`, dir).Run(); err != nil {
		return "", "", errUnmanagedBinary
	}
	b, err := exec.Command("/usr/bin/plutil", "-extract", "SJTUReleaseVersion", "raw", "-o", "-", filepath.Join(dir, "Contents", "Info.plist")).Output()
	v := "v" + strings.TrimSpace(string(b))
	if err != nil || !semver.IsValid(v) {
		return "", "", errUnmanagedBinary
	}
	digest, err := executableDigest(exe)
	return v, digest, err
}

func replaceSymlink(target, linkDest string) error {
	stage, err := os.MkdirTemp(filepath.Dir(target), ".link-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	link := filepath.Join(stage, AppName)
	if err := os.Symlink(linkDest, link); err != nil {
		return err
	}
	return os.Rename(link, target)
}

// Adopt /Applications/SJTU-MCP.app (or ~/Applications/SJTU-MCP.app) in place so
// CLI/Agents and MyGo updates stay aligned with the bundle the user launches.
func (s *Store) adoptApplicationsBundle(source, target, version string) error {
	supplied, _, err := bundleVersion(source, true)
	if err != nil || supplied != "v"+strings.TrimPrefix(version, "v") {
		return errUnmanagedBinary
	}
	bin := filepath.Dir(target)
	removeLocalBundle := false
	removeLegacyReceipt := false

	if link, err := os.Readlink(target); err == nil {
		if link == source {
			return nil
		}
		var prev string
		switch {
		case link == bundleCommand:
			prev = filepath.Join(bin, bundleCommand)
			removeLocalBundle = true
		case isApplicationsBundle(bundleFor(link)):
			prev = link
		default:
			return errUnmanagedBinary
		}
		if _, err := os.Lstat(prev); err == nil {
			old, _, err := installedVersion(prev)
			if err != nil {
				return err
			}
			if semver.Compare(old, supplied) > 0 {
				return nil
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	} else if _, statErr := os.Lstat(target); statErr == nil {
		old, _, err := installedVersion(target)
		if err != nil {
			return err
		}
		if semver.Compare(old, supplied) > 0 {
			return nil
		}
		removeLegacyReceipt = true
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return statErr
	}

	if err := replaceSymlink(target, source); err != nil {
		return err
	}
	if removeLocalBundle {
		_ = os.RemoveAll(filepath.Join(bin, "SJTU-MCP.app"))
	}
	if removeLegacyReceipt {
		_ = os.Remove(target + ".version")
	}
	return nil
}

func (s *Store) installBundle(source, target, version string, isolated bool) error {
	bin := filepath.Dir(target)
	inside := filepath.Join(bin, bundleCommand)
	src := bundleFor(source)
	if src == "" {
		// Never replace a single file or rewrite Info.plist in a sealed bundle.
		if link, err := os.Readlink(target); err == nil && isApplicationsBundle(bundleFor(link)) {
			if previous, _, err := installedVersion(link); err == nil &&
				semver.Compare(previous, "v"+strings.TrimPrefix(version, "v")) >= 0 {
				return nil
			}
			return errUnmanagedBinary
		}
		if bundleFor(inside) != "" {
			link, err := os.Readlink(target)
			if err != nil || link != bundleCommand {
				return errUnmanagedBinary
			}
			previous, _, err := installedVersion(inside)
			if err != nil {
				return err
			}
			if semver.Compare(previous, "v"+strings.TrimPrefix(version, "v")) >= 0 {
				return nil
			}
			return errUnmanagedBinary
		}
		return s.installLegacyBundle(source, target, version)
	}
	if !isolated && isApplicationsBundle(src) {
		return s.adoptApplicationsBundle(source, target, version)
	}
	if source == inside {
		if link, err := os.Readlink(target); err != nil || link != bundleCommand {
			return errUnmanagedBinary
		}
		return nil
	}
	supplied, hash, err := bundleVersion(source, false)
	if err != nil || supplied != "v"+strings.TrimPrefix(version, "v") {
		return errUnmanagedBinary
	}
	bundle := filepath.Join(bin, "SJTU-MCP.app")
	link, linkErr := os.Readlink(target)
	replacingLocal := false
	replacingAppLink := false
	oldFile := false
	previous := target
	if linkErr == nil {
		switch {
		case link == bundleCommand:
			replacingLocal = true
			previous = inside
		case isApplicationsBundle(bundleFor(link)):
			replacingAppLink = true
			previous = link
		default:
			return errUnmanagedBinary
		}
	} else if _, err := os.Lstat(bundle); !errors.Is(err, os.ErrNotExist) {
		return errUnmanagedBinary
	}
	if _, err := os.Lstat(previous); !errors.Is(err, os.ErrNotExist) || replacingLocal {
		old, oldHash, err := installedVersion(previous)
		if err != nil {
			return err
		}
		if semver.Compare(old, supplied) > 0 || old == supplied && oldHash == hash && bundleFor(previous) != "" {
			return nil
		}
		oldFile = !replacingLocal && !replacingAppLink
	}
	stage, err := os.MkdirTemp(bin, ".install-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	staged := filepath.Join(stage, "SJTU-MCP.app")
	if err = exec.Command("/usr/bin/ditto", src, staged).Run(); err != nil {
		return err
	}
	if err = filepath.WalkDir(staged, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if perm := info.Mode().Perm(); perm&0o022 != 0 {
			return os.Chmod(p, perm&^0o022)
		}
		return nil
	}); err != nil {
		return err
	}
	v, h, err := installedVersion(filepath.Join(stage, bundleCommand))
	if err != nil || v != supplied || h != hash {
		return errUnmanagedBinary
	}
	if replacingLocal {
		// Both paths are on the same volume. The previous app lands in stage.
		return unix.RenamexNp(staged, bundle, unix.RENAME_SWAP)
	}
	command := filepath.Join(stage, AppName)
	if err = os.Symlink(bundleCommand, command); err != nil {
		return err
	}
	if err = os.Rename(staged, bundle); err != nil {
		return err
	}
	if err = os.Rename(command, target); err != nil {
		_ = os.Rename(bundle, staged)
		return err
	}
	if oldFile {
		_ = os.Remove(target + ".version")
	}
	return nil
}
