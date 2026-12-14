package platform

import (
	"unsafe"
)

var (
	procGetConsoleWindow      = kernel32.NewProc("GetConsoleWindow")
	procGetConsoleProcessList = kernel32.NewProc("GetConsoleProcessList")
	procShowWindow            = user32.NewProc("ShowWindow")
)

const swHide = 0

// HideOwnConsole hides the console window when this process is the only one
// attached to it. That is the case when Windows starts the helper from the
// logon Run entry, so no black terminal should stay on screen. When the helper
// is launched from an existing terminal, the shell is also attached and the
// console is left alone so logs stay visible for debugging.
func HideOwnConsole() {
	window, _, _ := procGetConsoleWindow.Call()
	if window == 0 {
		return
	}
	var processes [8]uint32
	count, _, _ := procGetConsoleProcessList.Call(
		uintptr(unsafe.Pointer(&processes[0])),
		uintptr(len(processes)),
	)
	if count != 1 {
		return
	}
	procShowWindow.Call(window, swHide)
}
