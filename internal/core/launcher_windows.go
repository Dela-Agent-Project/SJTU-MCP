//go:build sjtu_launcher

package core

import _ "embed"

//go:embed cli-launcher.exe
var consoleLauncher []byte

func init() {
	windowsLauncher = consoleLauncher
}
