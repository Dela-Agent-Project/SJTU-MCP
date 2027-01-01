package gui

import (
	"context"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"golang.org/x/mod/semver"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

// Cancel network requests on exit, but let MyGo finish a file swap that has
// already started. Never terminate a running Agent or restart without a click.
func (a *API) stopUpdate() {
	a.stop()
	a.updateMu.Lock()
	a.updateMu.Unlock()
}

func (a *API) updateInfo() UpdateInfo {
	info := UpdateInfo{CurrentVersion: core.Version, Configured: true}
	if a.installed != "" {
		info.LatestVersion = a.installed
		info.Installed = true
		info.Message = "已安装 v" + a.installed + "，下次启动生效。"
		if runtime.GOOS == "darwin" {
			info.Message = "v" + a.installed + " 已就绪，退出后自动安装。"
		}
	} else if a.pending != nil {
		info.LatestVersion = a.pending.Version
		info.Available = true
		info.CanInstall = true
		info.Message = "发现新版本 v" + a.pending.Version
	}
	return info
}

// CheckUpdate keeps MyGo's checked offer on the Go side. The page can request
// its installation but cannot supply a URL, a path, or a different version.
func (a *API) CheckUpdate(ctx context.Context) UpdateInfo {
	a.updateMu.Lock()
	defer a.updateMu.Unlock()
	if a.installed != "" {
		return a.updateInfo()
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	defer context.AfterFunc(a.updateCtx, cancel)()
	if !a.autoUpdate {
		return a.checkDownload(ctx)
	}
	a.pending = nil
	info := a.updateInfo()
	if v := mygo.Updater.RolledBack(); v != "" {
		info.Message = "v" + v + " 启动失败，已恢复 v" + core.Version + "。"
		return info
	}
	up, err := mygo.Updater.Check(ctx)
	if err != nil {
		info = a.checkDownload(ctx)
		if info.Available {
			info.Message = "无法自动更新到 v" + info.LatestVersion + "，可手动下载。"
		}
		return info
	}
	if up == nil {
		info.LatestVersion = core.Version
		info.Message = "当前已是最新版本 (v" + core.Version + ")"
		return info
	}
	v := "v" + up.Version
	if semver.Canonical(v) != v || semver.Prerelease(v) != "" ||
		semver.Compare(v, "v"+strings.TrimPrefix(core.Version, "v")) <= 0 {
		info.Message = "更新版本信息异常，请稍后重试。"
		return info
	}
	a.pending = up
	return a.updateInfo()
}

// InstallUpdate uses MyGo's signature verification, staging and rollback.
func (a *API) InstallUpdate(ctx context.Context) UpdateInfo {
	a.updateMu.Lock()
	defer a.updateMu.Unlock()
	if a.installed != "" {
		return a.updateInfo()
	}
	info := a.updateInfo()
	if !a.autoUpdate || a.pending == nil {
		info.Message = "请先检查更新。"
		return info
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	defer context.AfterFunc(a.updateCtx, cancel)()
	err := a.svc.Store.UpdateLocal(ctx, func() error {
		return a.pending.Install(ctx, nil)
	})
	if err != nil {
		info.CanInstall = false
		info.DownloadURL = WebsiteURL
		info.Message = "自动安装未完成，请重新检查或从官网下载。"
		a.pending = nil
		return info
	}
	a.installed, a.pending = a.pending.Version, nil
	return a.updateInfo()
}

func (a *API) RestartUpdated() error {
	a.updateMu.Lock()
	ready := a.installed != ""
	a.updateMu.Unlock()
	if !ready {
		return core.NewFailure(core.ErrUsage)
	}
	mygo.App.Relaunch("gui")
	return nil
}
