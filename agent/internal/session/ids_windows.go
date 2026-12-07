package session

import (
	"os"
	"syscall"
	"unsafe"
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
