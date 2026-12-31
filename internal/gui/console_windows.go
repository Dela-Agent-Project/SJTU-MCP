package gui

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// Older Windows versions ignore consoleAllocationPolicy. Release a console
// created just for this GUI launch, never one shared with the caller's shell.
func releaseStandaloneConsole() {
	kernel := windows.NewLazySystemDLL("kernel32.dll")
	var pid uint32
	count, _, _ := kernel.NewProc("GetConsoleProcessList").Call(uintptr(unsafe.Pointer(&pid)), 1)
	if count == 1 {
		kernel.NewProc("FreeConsole").Call()
	}
}
