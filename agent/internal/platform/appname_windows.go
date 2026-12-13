package platform

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

var (
	versionDLL                  = syscall.NewLazyDLL("version.dll")
	procGetFileVersionInfoSizeW = versionDLL.NewProc("GetFileVersionInfoSizeW")
	procGetFileVersionInfoW     = versionDLL.NewProc("GetFileVersionInfoW")
	procVerQueryValueW          = versionDLL.NewProc("VerQueryValueW")

	appNameCache sync.Map // map[string]string
)

// ApplicationName returns a human readable executable name. Windows binaries
// carry a FileDescription resource ("Google Chrome"); the file name is only a
// fallback for binaries without version information.
func ApplicationName(path string) string {
	if path == "" {
		return ""
	}
	if cached, ok := appNameCache.Load(path); ok {
		return cached.(string)
	}
	name := fileDescription(path)
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	if name != "" {
		appNameCache.Store(path, name)
	}
	return name
}

func fileDescription(path string) string {
	pathPtr, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return ""
	}
	size, _, _ := procGetFileVersionInfoSizeW.Call(uintptr(unsafe.Pointer(pathPtr)), 0)
	if size == 0 {
		return ""
	}
	data := make([]byte, size)
	if ok, _, _ := procGetFileVersionInfoW.Call(
		uintptr(unsafe.Pointer(pathPtr)), 0, size, uintptr(unsafe.Pointer(&data[0])),
	); ok == 0 {
		return ""
	}

	translation, _ := syscall.UTF16PtrFromString(`\VarFileInfo\Translation`)
	var buffer unsafe.Pointer
	var length uint32
	if ok, _, _ := procVerQueryValueW.Call(
		uintptr(unsafe.Pointer(&data[0])),
		uintptr(unsafe.Pointer(translation)),
		uintptr(unsafe.Pointer(&buffer)),
		uintptr(unsafe.Pointer(&length)),
	); ok == 0 || length < 4 || buffer == nil {
		return ""
	}
	language := *(*uint16)(buffer)
	codepage := *(*uint16)(unsafe.Add(buffer, 2))

	key, err := syscall.UTF16PtrFromString(fmt.Sprintf(`\StringFileInfo\%04x%04x\FileDescription`, language, codepage))
	if err != nil {
		return ""
	}
	var value unsafe.Pointer
	var valueLength uint32
	if ok, _, _ := procVerQueryValueW.Call(
		uintptr(unsafe.Pointer(&data[0])),
		uintptr(unsafe.Pointer(key)),
		uintptr(unsafe.Pointer(&value)),
		uintptr(unsafe.Pointer(&valueLength)),
	); ok == 0 || value == nil || valueLength == 0 {
		return ""
	}
	units := unsafe.Slice((*uint16)(value), valueLength)
	return strings.TrimSpace(syscall.UTF16ToString(units))
}
