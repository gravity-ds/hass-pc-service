package platform

import (
	"unsafe"
)

var (
	procGetConsoleProcessList = kernel32.NewProc("GetConsoleProcessList")
	procFreeConsole           = kernel32.NewProc("FreeConsole")
)

// HideOwnConsole detaches this process from its console when it is the only
// one attached. That is the case when Windows starts the helper from a console
// shell or directly from Explorer. Under Windows Terminal, hiding the HWND
// from GetConsoleWindow only hides a pseudo console helper window, leaving the
// terminal window open; detaching lets conhost and Windows Terminal close it.
// When the helper is launched from an existing terminal, the shell is also
// attached and the console is left alone so logs stay visible for debugging.
func HideOwnConsole() {
	var processes [8]uint32
	count, _, _ := procGetConsoleProcessList.Call(
		uintptr(unsafe.Pointer(&processes[0])),
		uintptr(len(processes)),
	)
	if count != 1 {
		return
	}
	procFreeConsole.Call()
}
