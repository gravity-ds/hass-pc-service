package session

import (
	"fmt"
	"os"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procProcessIDToSessionID = syscall.NewLazyDLL("kernel32.dll").NewProc("ProcessIdToSessionId")

// currentSessionID returns the interactive session the helper runs in.
func currentSessionID() int {
	var id uint32
	ok, _, _ := procProcessIDToSessionID.Call(uintptr(os.Getpid()), uintptr(unsafe.Pointer(&id)))
	if ok == 0 {
		return 1
	}
	return int(id)
}

// acquireInstanceMutex allows exactly one helper per interactive session. It
// waits briefly so a helper started by the installer can replace one that the
// service just asked to exit.
func acquireInstanceMutex(wait time.Duration) (func(), bool) {
	name, err := syscall.UTF16PtrFromString(fmt.Sprintf(`Local\PCAgentSessionHelper-%d`, currentSessionID()))
	if err != nil {
		return func() {}, true
	}
	deadline := time.Now().Add(wait)
	for {
		handle, err := windows.CreateMutex(nil, false, name)
		if handle != 0 && err == nil {
			return func() { _ = windows.CloseHandle(handle) }, true
		}
		if handle != 0 {
			_ = windows.CloseHandle(handle)
			if err != nil && err != windows.ERROR_ALREADY_EXISTS {
				// Unusual failure: let the helper run rather than stay silent.
				return func() {}, true
			}
		}
		if time.Now().After(deadline) {
			return func() {}, false
		}
		time.Sleep(300 * time.Millisecond)
	}
}
