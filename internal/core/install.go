package core

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"golang.org/x/mod/semver"
)

var (
	errUnmanagedBinary = errors.New("unmanaged executable at install path")
	errUserPath        = errors.New("register user PATH")
)

// InstallLocal runs once at GUI/CLI startup. A custom data home stays self-contained.
func (s *Store) InstallLocal() {
	s.localExecutable, s.InstallWarning, s.UpdateBlocked = "", "", false
	err := s.installLocal(currentExecutable(), Version, registerUserPath)
	switch {
	case errors.Is(err, errUnmanagedBinary):
		s.InstallWarning = "安装目录中有其他同名文件，已保留。接入 Agent 将使用当前程序路径。"
	case errors.Is(err, errUserPath):
		s.InstallWarning = "程序已安装，请手动将程序所在的目录加入用户 PATH。"
	case err != nil && s.localExecutable != "":
		s.UpdateBlocked = true
		s.InstallWarning = "本机更新未完成。请检查安装目录权限，关闭可能占用旧版程序的客户端，再打开新版。"
	case err != nil:
		s.InstallWarning = "本地安装失败，请检查目录权限后重试。接入 Agent 将使用当前程序路径。"
	case s.HomeDir == "" && os.Getenv("SJTU_MCP_HOME") == "":
		if found, err := exec.LookPath(AppName); err == nil {
			if runtime.GOOS == "windows" && strings.EqualFold(filepath.Ext(found), ".com") {
				found = filepath.Join(filepath.Dir(found), AppName+".exe")
			}
			if !matchingExecutable(found, s.localExecutable) {
				s.InstallWarning = "终端中存在另一个 sjtu-mcp 命令，请检查 PATH 顺序。Agent 将使用本地安装路径。"
			}
		}
	}
}

func (s *Store) installLocal(source, version string, register func(string) error) error {
	home, err := s.DataHome()
	if err != nil {
		return err
	}
	bin := filepath.Join(home, "bin")
	isolated := s.HomeDir != "" || os.Getenv("SJTU_MCP_HOME") != ""
	if !isolated && runtime.GOOS == "windows" && !mygo.IsDev() && mygo.App.IsPackaged() {
		bin, err = windowsProgramDir()
		if err != nil {
			return err
		}
	}
	for _, dir := range []string{home, bin} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		info, err := os.Lstat(dir)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 ||
			(runtime.GOOS != "windows" && info.Mode().Perm()&0o022 != 0) {
			return os.ErrPermission
		}
	}
	target := filepath.Join(bin, AppName)
	if runtime.GOOS == "windows" {
		target += ".exe"
	}
	return s.exclusive(context.Background(), bin, func() error {
		install := s.installExecutable
		if runtime.GOOS == "darwin" && mygo.App.IsPackaged() {
			install = s.installBundle
		}
		if err := install(source, target, version); err != nil {
			return err
		}
		s.localExecutable = target
		if isolated {
			return nil
		}
		if err := register(bin); err != nil {
			return errors.Join(errUserPath, err)
		}
		return nil
	})
}

func sameExecutable(a, b string) bool {
	x, err := os.Stat(a)
	if err != nil {
		return false
	}
	y, err := os.Stat(b)
	return err == nil && os.SameFile(x, y)
}

func matchingExecutable(a, b string) bool {
	x, err := os.Stat(a)
	if err != nil || !x.Mode().IsRegular() {
		return false
	}
	y, err := os.Stat(b)
	if err != nil || !y.Mode().IsRegular() {
		return false
	}
	if os.SameFile(x, y) {
		return true
	}
	if x.Size() != y.Size() {
		return false
	}
	da, err := executableDigest(a)
	if err != nil {
		return false
	}
	db, err := executableDigest(b)
	return err == nil && da == db
}

func executableDigest(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func installedFileVersion(target string) (string, string, error) {
	for _, path := range []string{target, target + ".version"} {
		if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
			return "", "", errUnmanagedBinary
		}
	}
	raw, err := os.ReadFile(target + ".version")
	version, hash, ok := strings.Cut(string(raw), " ")
	if err != nil || !ok || !semver.IsValid(version) {
		return "", "", errUnmanagedBinary
	}
	digest, err := executableDigest(target)
	if err != nil || digest != hash {
		return "", "", errUnmanagedBinary
	}
	return version, hash, nil
}

// InstalledGUI returns only the verified local copy. An outside launcher (even
// a hard link in Downloads) must never let MyGo swap files in its own folder.
func (s *Store) InstalledGUI() (path string, running bool) {
	if s.localExecutable == "" || s.UpdateBlocked {
		return "", false
	}
	bin := filepath.Dir(s.localExecutable)
	realBin, err := filepath.EvalSymlinks(bin)
	if err != nil {
		return "", false
	}
	expected := filepath.Join(realBin, filepath.Base(s.localExecutable))
	if runtime.GOOS == "darwin" {
		expected = filepath.Join(realBin, bundleCommand)
	}
	path, err = filepath.EvalSymlinks(s.localExecutable)
	if err != nil || path != expected {
		return "", false
	}
	version, _, err := installedVersion(path)
	if err != nil {
		return "", false
	}
	running = path == currentExecutable()
	if running && version != "v"+strings.TrimPrefix(Version, "v") {
		return "", false
	}
	return path, running
}

// UpdateLocal keeps the GUI updater and a second installer from replacing the
// same files concurrently. Check the receipt again after taking the lock.
func (s *Store) UpdateLocal(ctx context.Context, install func() error) error {
	if s.localExecutable == "" {
		return errUnmanagedBinary
	}
	return s.exclusive(ctx, filepath.Dir(s.localExecutable), func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, running := s.InstalledGUI(); !running {
			return errUnmanagedBinary
		}
		return install()
	})
}

// Only replace a copy we installed and whose contents still match our receipt.
// Running the installed command itself takes the fast path without hashing.
func (s *Store) installExecutable(source, target, version string) error {
	version = "v" + strings.TrimPrefix(version, "v")
	if !semver.IsValid(version) {
		return os.ErrInvalid
	}
	receipt := target + ".version"
	info, err := os.Lstat(target)
	if err == nil {
		if !info.Mode().IsRegular() {
			return errUnmanagedBinary
		}
		if sameExecutable(source, target) {
			return nil
		}
		previous, installed, err := installedVersion(target)
		if err != nil {
			return err
		}
		// On Windows a running MCP child can prevent replacement. Keep the
		// verified installation path even if updating the file fails.
		s.localExecutable = target
		if semver.Compare(previous, version) > 0 {
			return nil
		}
		if previous == version {
			current, err := executableDigest(source)
			if err != nil {
				return err
			}
			if current == installed {
				return nil
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	src, err := os.Open(source)
	if err != nil {
		return err
	}
	defer src.Close()
	tmp, err := os.CreateTemp(filepath.Dir(target), ".sjtu-mcp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(tmp, h), src)
	if err == nil {
		err = tmp.Chmod(0o700)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), target); err != nil {
		return err
	}
	return atomicWriteFile(receipt, fmt.Appendf(nil, "%s %x", version, h.Sum(nil)))
}
