package platform

import (
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

const (
	processQueryLimitedInformation = 0x1000
	monitorDefaultToNearest        = 2
	fallbackTitleLength            = 1024
)

var (
	procGetForegroundWindow        = user32.NewProc("GetForegroundWindow")
	procGetWindowThreadProcessID   = user32.NewProc("GetWindowThreadProcessId")
	procGetWindowTextLengthW       = user32.NewProc("GetWindowTextLengthW")
	procGetWindowTextW             = user32.NewProc("GetWindowTextW")
	procGetWindowRect              = user32.NewProc("GetWindowRect")
	procMonitorFromWindow          = user32.NewProc("MonitorFromWindow")
	procGetMonitorInfoW            = user32.NewProc("GetMonitorInfoW")
	procOpenProcess                = kernel32.NewProc("OpenProcess")
	procQueryFullProcessImageNameW = kernel32.NewProc("QueryFullProcessImageNameW")
	procCloseHandle                = kernel32.NewProc("CloseHandle")
)

type winRect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

type winMonitorInfo struct {
	CbSize    uint32
	RcMonitor winRect
	RcWork    winRect
	DwFlags   uint32
}

func ActiveWindow(includeTitle bool) (WindowInfo, bool) {
	window, _, _ := procGetForegroundWindow.Call()
	if window == 0 {
		return WindowInfo{}, false
	}
	var pid uint32
	procGetWindowThreadProcessID.Call(window, uintptr(unsafe.Pointer(&pid)))
	exe := processImagePath(pid)
	name := ApplicationName(exe)
	if name == "" {
		return WindowInfo{}, false
	}
	info := WindowInfo{
		AppName:              name,
		AppID:                strings.ToLower(exe),
		PID:                  int32(pid),
		AccessibilityGranted: true,
	}
	if includeTitle {
		info.Title = windowTitle(window)
		info.Fullscreen = windowFullscreen(window)
	}
	return info, true
}

func processImagePath(pid uint32) string {
	handle, _, _ := procOpenProcess.Call(processQueryLimitedInformation, 0, uintptr(pid))
	if handle == 0 {
		return ""
	}
	defer procCloseHandle.Call(handle)

	buffer := make([]uint16, syscall.MAX_LONG_PATH)
	size := uint32(len(buffer))
	ok, _, _ := procQueryFullProcessImageNameW.Call(
		handle,
		0,
		uintptr(unsafe.Pointer(&buffer[0])),
		uintptr(unsafe.Pointer(&size)),
	)
	if ok == 0 || size == 0 {
		return ""
	}
	return syscall.UTF16ToString(buffer[:size])
}

func windowTitle(window uintptr) string {
	length, _, _ := procGetWindowTextLengthW.Call(window)
	if length == 0 {
		return ""
	}
	if length > fallbackTitleLength {
		length = fallbackTitleLength
	}
	buffer := make([]uint16, length+1)
	copied, _, _ := procGetWindowTextW.Call(window, uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)))
	if copied == 0 {
		return ""
	}
	return strings.TrimSpace(syscall.UTF16ToString(buffer[:copied]))
}

func windowFullscreen(window uintptr) bool {
	var bounds winRect
	if ok, _, _ := procGetWindowRect.Call(window, uintptr(unsafe.Pointer(&bounds))); ok == 0 {
		return false
	}
	monitor, _, _ := procMonitorFromWindow.Call(window, monitorDefaultToNearest)
	if monitor == 0 {
		return false
	}
	info := winMonitorInfo{CbSize: uint32(unsafe.Sizeof(winMonitorInfo{}))}
	if ok, _, _ := procGetMonitorInfoW.Call(monitor, uintptr(unsafe.Pointer(&info))); ok == 0 {
		return false
	}
	target := info.RcMonitor
	return bounds.Left <= target.Left+1 &&
		bounds.Top <= target.Top+1 &&
		bounds.Right >= target.Right-1 &&
		bounds.Bottom >= target.Bottom-1
}

// MicrophoneInUse reports whether any application currently holds a capture
// stream, using the same consent store Windows Settings displays.
func MicrophoneInUse() (bool, bool) {
	const path = `Software\Microsoft\Windows\CurrentVersion\CapabilityAccessManager\ConsentStore\microphone`
	inUse := consentStoreInUse(registry.CURRENT_USER, path) || consentStoreInUse(registry.LOCAL_MACHINE, path)
	return inUse, true
}

func consentStoreInUse(root registry.Key, path string) bool {
	key, err := registry.OpenKey(root, path, registry.READ)
	if err != nil {
		return false
	}
	defer key.Close()

	if consentKeyInUse(key) {
		return true
	}
	names, err := key.ReadSubKeyNames(0)
	if err != nil {
		return false
	}
	for _, name := range names {
		sub, err := registry.OpenKey(key, name, registry.READ)
		if err != nil {
			continue
		}
		used := consentKeyInUse(sub)
		if !used && strings.EqualFold(name, "NonPackaged") {
			used = nonPackagedConsentInUse(sub)
		}
		sub.Close()
		if used {
			return true
		}
	}
	return false
}

func nonPackagedConsentInUse(key registry.Key) bool {
	names, err := key.ReadSubKeyNames(0)
	if err != nil {
		return false
	}
	for _, name := range names {
		app, err := registry.OpenKey(key, name, registry.READ)
		if err != nil {
			continue
		}
		used := consentKeyInUse(app)
		app.Close()
		if used {
			return true
		}
	}
	return false
}

func consentKeyInUse(key registry.Key) bool {
	start, _, err := key.GetIntegerValue("LastUsedTimeStart")
	if err != nil {
		return false
	}
	stop, _, err := key.GetIntegerValue("LastUsedTimeStop")
	if err != nil {
		return false
	}
	return start > stop
}

func AudioOutput() (*AudioDevice, bool) {
	device, err := systemAudioOutput()
	if err != nil || device == nil || device.Name == "" {
		return nil, false
	}
	return device, true
}

func AccessibilityGranted() bool { return true }

func RequestAccessibility() {}

func ActiveWindowSupported() bool    { return true }
func MicrophoneInUseSupported() bool { return true }
func AudioOutputSupported() bool     { return true }
