package main

import (
	"os"

	"golang.org/x/sys/windows"
)

func init() {
	if len(os.Args) < 2 || os.Args[1] == "gui" || os.Args[1] == "install" || (isPipe(os.Stdin) && isPipe(os.Stdout)) {
		return
	}
	const attachParentProcess = 0xffffffff
	ok, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("AttachConsole").Call(attachParentProcess)
	if ok == 0 {
		return
	}
	// Go initialized its streams before the GUI process joined the terminal.
	// Reopen only console handles, preserving pipes and file redirection.
	for id, stream := range map[uint32]**os.File{
		windows.STD_INPUT_HANDLE:  &os.Stdin,
		windows.STD_OUTPUT_HANDLE: &os.Stdout,
		windows.STD_ERROR_HANDLE:  &os.Stderr,
	} {
		h, err := windows.GetStdHandle(id)
		var mode uint32
		if err != nil || windows.GetConsoleMode(h, &mode) != nil {
			continue
		}
		name := "CONOUT$"
		if id == windows.STD_INPUT_HANDLE {
			name = "CONIN$"
		}
		if f, err := os.OpenFile(name, os.O_RDWR, 0); err == nil {
			*stream = f
		}
	}
}
