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
	for _, p := range []string{dir, filepath.Join(dir, "Contents"), filepath.Dir(exe), exe} {
		info, err := os.Lstat(p)
		if err != nil || info.Mode()&os.ModeSymlink != 0 || (checkPerms && info.Mode().Perm()&0o022 != 0) {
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

func (s *Store) installBundle(source, target, version string) error {
	bin := filepath.Dir(target)
	inside := filepath.Join(bin, bundleCommand)
	src := bundleFor(source)
	if src == "" {
		// Never replace a single file or rewrite Info.plist in a sealed bundle.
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
	replacing := linkErr == nil
	oldFile := false
	previous := target
	if replacing {
		if link != bundleCommand {
			return errUnmanagedBinary
		}
		previous = inside
	} else if _, err := os.Lstat(bundle); !errors.Is(err, os.ErrNotExist) {
		return errUnmanagedBinary
	}
	if _, err := os.Lstat(previous); !errors.Is(err, os.ErrNotExist) || replacing {
		old, oldHash, err := installedVersion(previous)
		if err != nil {
			return err
		}
		if semver.Compare(old, supplied) > 0 || old == supplied && oldHash == hash && bundleFor(previous) != "" {
			return nil
		}
		oldFile = !replacing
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
	if replacing {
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
