package gui

import (
	"embed"
	"io/fs"
	"mime"
	"os/exec"
	"runtime"

	"github.com/egoist/mygo"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
)

//go:embed all:web
var webAssets embed.FS

// MyGo detects existing Windows resources in the main package.
//
//go:generate node generate-icons.mjs
//go:generate -command render npx --yes --package=@resvg/resvg-js-cli@2.6.2-beta.1 resvg-js --no-system-font
//go:generate render wheel-ink.svg wheel-ink.png
//go:generate render wheel-white.svg wheel-white.png
//go:generate render icon.svg icon.png
//go:generate go run github.com/tc-hib/go-winres@v0.3.3 make --in winres.json --arch amd64 --out ../../cmd/sjtu-mcp/icon
//go:embed icon.png
var appIcon []byte

var openTabEvent = mygo.NewEvent[string]("sjtu:open-tab")

func init() {
	// Ensure ES module scripts and stylesheets always receive standard MIME types
	// even if the host OS registry has custom overrides (common on Windows).
	_ = mime.AddExtensionType(".js", "text/javascript; charset=utf-8")
	_ = mime.AddExtensionType(".mjs", "text/javascript; charset=utf-8")
	_ = mime.AddExtensionType(".css", "text/css; charset=utf-8")
	_ = mime.AddExtensionType(".svg", "image/svg+xml")
}

func mainWindowOptions() mygo.WindowOptions {
	var work mygo.Rectangle
	if runtime.GOOS == "windows" {
		// MyGo centers the window in the primary work area, already in the
		// same logical pixels as WindowOptions and excluding the taskbar.
		work = mygo.Screen.PrimaryDisplay().WorkArea
	}
	return mainWindowOptionsFor(work)
}

func mainWindowOptionsFor(work mygo.Rectangle) mygo.WindowOptions {
	// Leave room to grab the resize edges when shrinking an oversized window.
	fit := func(preferred, minimum, available int) (int, int) {
		if available <= 0 || preferred <= available {
			return preferred, minimum
		}
		const margin = 16
		minimum = min(minimum, available)
		return max(minimum, available-2*margin), minimum
	}
	width, minWidth := fit(1500, 640, work.Width)
	height, minHeight := fit(1000, 480, work.Height)
	return mygo.WindowOptions{
		Title:           core.DisplayName,
		TitleBarStyle:   mygo.TitleBarHidden,
		TitleBarHeight:  60, // 48 CSS pixels at the default 125% zoom.
		Width:           width,
		Height:          height,
		MinWidth:        minWidth,
		MinHeight:       minHeight,
		Page:            mygo.PageOptions{ZoomFactor: defaultZoom},
		BackgroundColor: "light-dark(#f4f4f6, #1a1a1e)",
		URL:             "/",
	}
}

// Run starts the MyGO desktop application with the embedded web frontend.
func Run(svc *services.Client, initialTab string) error {
	releaseStandaloneConsole()

	mygo.App.SetName(core.DisplayName)
	mygo.App.SetVersion(core.Version)
	svc.Store.InstallLocal()
	// Run release GUIs from our own directory. MyGo replaces the application
	// beside its running executable, never the download or npm's cached copy.
	if mygo.App.IsPackaged() && !mygo.IsDev() {
		if path, running := svc.Store.InstalledGUI(); path != "" && !running {
			arg := "gui"
			if initialTab == "agents" {
				arg = "install"
			}
			cmd := exec.Command(path, arg)
			if err := cmd.Start(); err == nil {
				return cmd.Process.Release()
			}
			svc.Store.InstallWarning = "无法打开本机安装的程序，已改用当前文件。请手动更新。"
		}
	}
	// Take the single-instance lock in the process that owns the window.
	if !mygo.App.RequestSingleInstanceLock() {
		return nil
	}

	sub, err := fs.Sub(webAssets, "web")
	if err != nil {
		return err
	}
	mygo.SetFrontend(sub)
	api := NewAPI(svc, initialTab)
	mygo.Bind(api)
	mygo.App.OnQuit(api.stopUpdate)

	mygo.App.OnReady(func() {
		// On Windows amd64 MyGO loads the multi-size icon from the executable.
		if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
			_ = mygo.App.Dock.SetIcon(appIcon)
		}
		win := mygo.NewWindow(mainWindowOptions())
		mygo.App.OnSecondInstance(func(args []string, _ string) {
			win.Restore()
			win.Focus()
			if len(args) == 1 && args[0] == "install" {
				_ = openTabEvent.Emit(win, "agents")
			}
		})
	})

	return mygo.App.Run()
}
