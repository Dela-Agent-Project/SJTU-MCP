package core

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\me.changyo.sjtumcp`

var windowsLauncher []byte

// MyGo records a user's chosen directory before invoking customInstall.
// Before Setup has run, standalone downloads and npx use its default too.
func windowsProgramDir() (string, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, uninstallKey, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		root, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
		if err != nil {
			return "", err
		}
		return filepath.Join(root, "Programs", DisplayName), nil
	}
	if err != nil {
		return "", err
	}
	defer k.Close()
	return installedDirectory(k)
}

func installedDirectory(k registry.Key) (string, error) {
	dir, _, err := k.GetStringValue("InstallLocation")
	if err != nil || !filepath.IsAbs(dir) || strings.ContainsAny(dir, ";%\"\r\n") {
		return "", os.ErrInvalid
	}
	for _, name := range []string{AppName + ".exe", "Uninstall.exe"} {
		if info, err := os.Lstat(filepath.Join(dir, name)); err != nil || !info.Mode().IsRegular() {
			return "", os.ErrInvalid
		}
	}
	return filepath.Clean(dir), nil
}

// ConfigureWindowsInstall is called by MyGo's installer hooks only for the
// registered executable. It never copies the program or opens the data store.
func ConfigureWindowsInstall(remove bool) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, uninstallKey, registry.QUERY_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	dir, err := installedDirectory(k)
	if err != nil {
		return err
	}
	exe := filepath.Join(dir, AppName+".exe")
	if !strings.EqualFold(currentExecutable(), exe) {
		return os.ErrInvalid
	}
	if remove {
		launcher := filepath.Join(dir, AppName+".com")
		if data, err := os.ReadFile(launcher); err == nil && len(windowsLauncher) > 0 && bytes.Equal(data, windowsLauncher) {
			if err := os.Remove(launcher); err != nil {
				return err
			}
		}
		added, err := os.ReadFile(filepath.Join(dir, ".sjtu-mcp-path"))
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil || !strings.EqualFold(string(added), dir) {
			return err
		}
		_, err = updateWindowsPath(string(added), true)
		return err
	}
	hash, err := executableDigest(exe)
	if err != nil {
		return err
	}
	if err := atomicWriteFile(exe+".version", []byte("v"+Version+" "+hash)); err != nil {
		return err
	}
	return registerUserPath(dir)
}

// The single-file executable can register PATH before Setup is ever run.
// Remember the exact entry we added, and leave pre-existing entries alone.
func registerUserPath(bin string) error {
	launcher := filepath.Join(bin, AppName+".com")
	if _, err := os.Lstat(launcher); len(windowsLauncher) > 0 && errors.Is(err, os.ErrNotExist) {
		if err := atomicWriteFile(launcher, windowsLauncher); err != nil {
			return err
		}
	}
	added, err := updateWindowsPath(bin, false)
	if err != nil || !added {
		return err
	}
	return atomicWriteFile(filepath.Join(bin, ".sjtu-mcp-path"), []byte(bin))
}

// Never write the process PATH back: it also contains machine and shell entries.
func updateWindowsPath(bin string, remove bool) (bool, error) {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, `Environment`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return false, err
	}
	defer k.Close()
	raw, kind, err := k.GetStringValue("Path")
	if errors.Is(err, registry.ErrNotExist) {
		raw, kind = "", registry.EXPAND_SZ
	} else if err != nil {
		return false, err
	}
	updated, err := appendWindowsPath(raw, bin, kind)
	if remove && err == nil {
		updated = removeWindowsPath(raw, bin)
	}
	if err != nil || updated == raw {
		return false, err
	}
	if kind == registry.EXPAND_SZ {
		err = k.SetExpandStringValue("Path", updated)
	} else {
		err = k.SetStringValue("Path", updated)
	}
	if err != nil {
		return false, err
	}

	// Tell Explorer to refresh the environment inherited by newly opened terminals.
	const (
		hwndBroadcast   = 0xffff
		wmSettingChange = 0x001a
		smtoAbortIfHung = 0x0002
	)
	env, _ := windows.UTF16PtrFromString("Environment")
	send := windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageTimeoutW")
	_, _, _ = send.Call(hwndBroadcast, wmSettingChange, 0, uintptr(unsafe.Pointer(env)), smtoAbortIfHung, 1000, 0)
	return true, nil
}

// Remove only the exact unquoted entry that we added. Keep the spelling,
// quotes, environment variables and empty components of every other entry.
func removeWindowsPath(raw, bin string) string {
	quoted, start := false, 0
	for i := 0; i <= len(raw); i++ {
		if i < len(raw) && raw[i] == '"' {
			quoted = !quoted
		}
		if i < len(raw) && (raw[i] != ';' || quoted) {
			continue
		}
		if raw[start:i] == bin {
			if i < len(raw) {
				return raw[:start] + raw[i+1:]
			}
			return raw[:max(0, start-1)]
		}
		start = i + 1
	}
	return raw
}

func appendWindowsPath(raw, bin string, kind uint32) (string, error) {
	if !filepath.IsAbs(bin) || strings.ContainsAny(bin, ";%\"\r\n") || strings.Count(raw, "\"")%2 != 0 ||
		(kind != registry.SZ && kind != registry.EXPAND_SZ) {
		return raw, os.ErrInvalid
	}
	for _, dir := range filepath.SplitList(raw) {
		dir = strings.TrimSpace(dir)
		if kind == registry.EXPAND_SZ && strings.Contains(dir, "%") {
			if expanded, err := registry.ExpandString(dir); err == nil {
				dir = expanded
			}
		}
		if strings.EqualFold(filepath.Clean(dir), filepath.Clean(bin)) {
			return raw, nil
		}
	}
	if raw != "" && !strings.HasSuffix(raw, ";") {
		raw += ";"
	}
	return raw + bin, nil
}
