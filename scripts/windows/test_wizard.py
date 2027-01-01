"""Exercise the real NSIS pages on a disposable GitHub Windows desktop."""
import ctypes
import os
from pathlib import Path
import subprocess
import time

from pywinauto import Application
from pywinauto.win32structures import RECT

if os.environ.get("RUNNER_ENVIRONMENT") != "github-hosted" or os.environ.get("GITHUB_ACTIONS") != "true":
    raise RuntimeError("Use a disposable GitHub-hosted Windows machine")

root = Path(os.environ["RUNNER_TEMP"])
screens = root / "installer-screens"
screens.mkdir()
version = os.environ["INSTALLER_VERSION"]
setup = root / "setup-check" / f"sjtu-mcp-setup-{version}-amd64.exe"
default = Path(os.environ["LOCALAPPDATA"]) / "Programs" / "SJTU-MCP"
if default.exists():
    raise RuntimeError("Expected a clean Windows user profile")

app = Application(backend="win32").start(f'"{setup}"')
window = app.window(title_re=".*SJTU-MCP.*", class_name="#32770")


def control(**criteria):
    item = window.child_window(visible_only=True, **criteria)
    item.wait("ready", timeout=35)
    return item.wrapper_object()


def capture(name):
    window.wait("visible", timeout=15)
    time.sleep(0.4)
    # The normal window rectangle includes invisible resize handles. Use
    # the Desktop Window Manager's visible frame to capture just our app.
    bounds = RECT()
    if ctypes.windll.dwmapi.DwmGetWindowAttribute(window.handle, 9, ctypes.byref(bounds), ctypes.sizeof(bounds)):
        bounds = window.rectangle()
    window.capture_as_image(rect=bounds).save(screens / (name + ".png"))
    print(name, [item.window_text() for item in window.descendants()
                 if item.is_visible() and item.window_text()])


try:
    control(title="一键安装")
    capture("welcome")
    control(title="更改安装位置").click_input()
    directory = control(control_id=1019)
    capture("directory")
    if Path(directory.window_text()) != default:
        raise RuntimeError("Directory page does not show the per-user default")
    control(control_id=3).click_input()  # Back
    control(title="一键安装").click_input()
    control(title="创建桌面快捷方式")
    capture("finish")
    if not (default / "sjtu-mcp.exe").is_file():
        raise RuntimeError("One click did not install at the default path")
    # Do not launch the desktop app at the end of this installer-only test.
    launch = control(class_name="Button", title_re=".*SJTU-MCP.*")
    launch.uncheck()
    control(control_id=1).click_input()  # Finish
    app.wait_for_process_exit(timeout=20)
    desktop = Path(os.environ["USERPROFILE"]) / "Desktop" / "SJTU-MCP.lnk"
    if not desktop.is_file():
        raise RuntimeError("Finish page did not create the desktop shortcut")
    subprocess.run([str(default / "Uninstall.exe"), "/S"], check=True, timeout=30)
    deadline = time.monotonic() + 30
    while default.exists() and time.monotonic() < deadline:
        time.sleep(0.2)
    if default.exists() or desktop.exists():
        raise RuntimeError("Uninstall left the program or desktop shortcut behind")
except Exception:
    if window.exists(timeout=1):
        capture("failure")
    raise
