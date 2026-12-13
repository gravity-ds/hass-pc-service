package collect

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"github.com/gravity-ds/hass-pc-service/agent/internal/platform"
)

var (
	guiUser32   = syscall.NewLazyDLL("user32.dll")
	guiKernel32 = syscall.NewLazyDLL("kernel32.dll")

	procEnumWindows                = guiUser32.NewProc("EnumWindows")
	procIsWindowVisible            = guiUser32.NewProc("IsWindowVisible")
	procGetWindowTextLengthW       = guiUser32.NewProc("GetWindowTextLengthW")
	procGetClassNameW              = guiUser32.NewProc("GetClassNameW")
	procGetWindowThreadProcessID   = guiUser32.NewProc("GetWindowThreadProcessId")
	procOpenProcess                = guiKernel32.NewProc("OpenProcess")
	procQueryFullProcessImageNameW = guiKernel32.NewProc("QueryFullProcessImageNameW")
	procCloseHandle                = guiKernel32.NewProc("CloseHandle")

	// EnumWindows needs a callback for the duration of the scan. A single
	// package-level callback is registered once: syscall.NewCallback entries
	// are never released, so creating one per scan would leak.
	enumWindowsProc = syscall.NewCallback(collectWindowApp)

	guiScanMu sync.Mutex
	guiScan   *guiAppScan
)

// Windows shell and input surfaces own windows but are not applications a user
// "opened", so they are skipped alongside broker processes that host UWP
// windows on behalf of another executable.
var ignoredWindowClasses = map[string]bool{
	"progman":                               true,
	"workerw":                               true,
	"shell_traywnd":                         true,
	"shell_secondarytraywnd":                true,
	"windows.ui.core.corewindow":            true,
	"applicationmanager_desktopshellwindow": true,
}

var ignoredExecutables = map[string]bool{
	"textinputhost.exe":           true,
	"searchhost.exe":              true,
	"searchapp.exe":               true,
	"startmenuexperiencehost.exe": true,
	"shellexperiencehost.exe":     true,
	"applicationframehost.exe":    true,
	"lockapp.exe":                 true,
	"systemsettings.exe":          true,
	"pc-agent.exe":                true,
}

type guiAppScan struct {
	apps       map[string]appBundle
	systemRoot string
}

// runningAppBundles lists user-facing applications that own a visible window.
func (c *Collector) runningAppBundles() map[string]appBundle {
	apps := map[string]appBundle{}
	guiScanMu.Lock()
	guiScan = &guiAppScan{
		apps:       apps,
		systemRoot: strings.ToLower(strings.TrimSpace(os.Getenv("SystemRoot"))),
	}
	guiScanMu.Unlock()

	procEnumWindows.Call(enumWindowsProc, 0)

	guiScanMu.Lock()
	guiScan = nil
	guiScanMu.Unlock()
	return apps
}

func collectWindowApp(window, _ uintptr) uintptr {
	guiScanMu.Lock()
	defer guiScanMu.Unlock()
	if guiScan == nil {
		return 1
	}
	if visible, _, _ := procIsWindowVisible.Call(window); visible == 0 {
		return 1
	}
	if length, _, _ := procGetWindowTextLengthW.Call(window); length == 0 {
		return 1
	}
	if isShellWindow(window) {
		return 1
	}
	var pid uint32
	procGetWindowThreadProcessID.Call(window, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return 1
	}
	exe := processImagePath(pid)
	if exe == "" || isSystemExecutable(exe, guiScan.systemRoot) {
		return 1
	}
	key := strings.ToLower(exe)
	if _, ok := guiScan.apps[key]; ok {
		return 1
	}
	guiScan.apps[key] = appBundle{
		ID:   key,
		Name: platform.ApplicationName(exe),
	}
	return 1
}

func isShellWindow(window uintptr) bool {
	buffer := make([]uint16, 256)
	length, _, _ := procGetClassNameW.Call(window, uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)))
	if length == 0 {
		return false
	}
	return ignoredWindowClasses[strings.ToLower(syscall.UTF16ToString(buffer[:length]))]
}

func isSystemExecutable(exe, systemRoot string) bool {
	if ignoredExecutables[strings.ToLower(filepath.Base(exe))] {
		return true
	}
	if systemRoot == "" {
		return false
	}
	lower := strings.ToLower(exe)
	root := strings.ToLower(strings.TrimRight(systemRoot, `\`))
	for _, prefix := range []string{`\system32\`, `\syswow64\`, `\systemapps\`, `\winsxs\`} {
		if strings.HasPrefix(lower, root+prefix) {
			return true
		}
	}
	return false
}

func processImagePath(pid uint32) string {
	const processQueryLimitedInformation = 0x1000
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
