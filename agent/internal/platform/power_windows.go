package platform

import (
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

// Windows does not expose a "is the display on" getter, so the agent keeps a
// hidden top-level window that listens for GUID_CONSOLE_DISPLAY_STATE changes.
// The value starts as "on" and self-corrects on the first power broadcast.
const (
	wmPowerBroadcast         = 0x0218
	pbtPowerSettingChange    = 0x8013
	deviceNotifyWindowHandle = 0x00000000
	consoleDisplayOff        = 0
	consoleDisplayDimmed     = 2
)

var consoleDisplayStateGUID = [16]byte{
	0x56, 0x95, 0xe6, 0x6f, 0x4a, 0x70, 0xa0, 0x47,
	0x8f, 0x24, 0xc2, 0x8d, 0x93, 0x6f, 0xda, 0x47,
}

type powerBroadcastSetting struct {
	PowerSetting [16]byte
	DataLength   uint32
	Data         [4]byte
}

var (
	displayOnce  sync.Once
	displayOn    atomic.Int32
	displayReady atomic.Bool

	procGetMessageW                      = user32.NewProc("GetMessageW")
	procTranslateMessage                 = user32.NewProc("TranslateMessage")
	procDispatchMessageW                 = user32.NewProc("DispatchMessageW")
	procRegisterClassExW                 = user32.NewProc("RegisterClassExW")
	procCreateWindowExW                  = user32.NewProc("CreateWindowExW")
	procDefWindowProcW                   = user32.NewProc("DefWindowProcW")
	procRegisterPowerSettingNotification = user32.NewProc("RegisterPowerSettingNotification")
	procGetModuleHandleW                 = kernel32.NewProc("GetModuleHandleW")

	displayWndProc = syscall.NewCallback(func(hwnd, msg, wparam, lparam uintptr) uintptr {
		if msg == wmPowerBroadcast && wparam == pbtPowerSettingChange && lparam != 0 {
			setting := (*powerBroadcastSetting)(unsafe.Pointer(lparam))
			if setting.PowerSetting == consoleDisplayStateGUID && setting.DataLength >= 4 {
				displayOn.Store(boolFlag(setting.Data[0] != consoleDisplayOff && setting.Data[0] != consoleDisplayDimmed))
			}
		}
		result, _, _ := procDefWindowProcW.Call(hwnd, msg, wparam, lparam)
		return result
	})
)

type wndClassExW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type msgW struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      struct{ X, Y int32 }
}

func boolFlag(value bool) int32 {
	if value {
		return 1
	}
	return 0
}

// displayMonitored reports the cached display state. The listener is started
// lazily because most agent sessions never ask for it before HA polls.
func displayMonitored() (bool, bool) {
	displayOnce.Do(startDisplayMonitor)
	if !displayReady.Load() {
		return false, false
	}
	return displayOn.Load() == 1, true
}

func startDisplayMonitor() {
	displayOn.Store(1)
	started := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		className, _ := syscall.UTF16PtrFromString("PcAgentPowerState")
		instance, _, _ := procGetModuleHandleW.Call(0)
		class := wndClassExW{
			CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
			LpfnWndProc:   displayWndProc,
			HInstance:     instance,
			LpszClassName: className,
		}
		if result, _, _ := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&class))); result == 0 {
			close(started)
			return
		}
		window, _, _ := procCreateWindowExW.Call(
			0,
			uintptr(unsafe.Pointer(className)),
			uintptr(unsafe.Pointer(className)),
			0,
			0, 0, 0, 0,
			0, 0, instance, 0,
		)
		if window == 0 {
			close(started)
			return
		}
		if result, _, _ := procRegisterPowerSettingNotification.Call(
			window,
			uintptr(unsafe.Pointer(&consoleDisplayStateGUID)),
			deviceNotifyWindowHandle,
		); result == 0 {
			close(started)
			return
		}

		displayReady.Store(true)
		close(started)

		var message msgW
		for {
			result, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0)
			if int32(result) <= 0 {
				return
			}
			procTranslateMessage.Call(uintptr(unsafe.Pointer(&message)))
			procDispatchMessageW.Call(uintptr(unsafe.Pointer(&message)))
		}
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
	}
}
