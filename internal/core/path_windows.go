package core

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Never write the process PATH back: it also contains machine and shell entries.
func registerUserPath(bin string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, `Environment`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	raw, kind, err := k.GetStringValue("Path")
	if errors.Is(err, registry.ErrNotExist) {
		raw, kind = "", registry.EXPAND_SZ
	} else if err != nil {
		return err
	}
	updated, err := appendWindowsPath(raw, bin, kind)
	if err != nil || updated == raw {
		return err
	}
	if kind == registry.EXPAND_SZ {
		err = k.SetExpandStringValue("Path", updated)
	} else {
		err = k.SetStringValue("Path", updated)
	}
	if err != nil {
		return err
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
	return nil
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
