package platform

/*
#cgo LDFLAGS: -framework Cocoa -framework ApplicationServices -framework CoreAudio -framework CoreFoundation
#include <stdlib.h>
#include <stdbool.h>

void pc_active_window(char **app_name, char **app_id, int *pid, char **title, int include_title, int *fullscreen, int *accessibility);
int pc_microphone_in_use(void);
void pc_audio_output(char **name, char **transport, int *headphones);
int pc_accessibility_granted(void);
void pc_request_accessibility(void);
*/
import "C"

import (
	"unsafe"
)

func ActiveWindow(includeTitle bool) (WindowInfo, bool) {
	var appName, appID, title *C.char
	var pid C.int
	var fullscreen, accessibility C.int
	include := C.int(0)
	if includeTitle {
		include = 1
	}
	C.pc_active_window(&appName, &appID, &pid, &title, include, &fullscreen, &accessibility)
	info := WindowInfo{
		AppName:              takeCString(appName),
		AppID:                takeCString(appID),
		Title:                takeCString(title),
		PID:                  int32(pid),
		Fullscreen:           fullscreen != 0,
		AccessibilityGranted: accessibility != 0,
	}
	if !includeTitle {
		info.Title = ""
		info.Fullscreen = false
	}
	return info, info.AppName != ""
}

func MicrophoneInUse() (bool, bool) {
	return C.pc_microphone_in_use() != 0, true
}

func AudioOutput() (*AudioDevice, bool) {
	var name, transport *C.char
	var headphones C.int
	C.pc_audio_output(&name, &transport, &headphones)
	out := &AudioDevice{
		Name:       takeCString(name),
		Transport:  takeCString(transport),
		Headphones: headphones != 0,
	}
	return out, out.Name != ""
}

func AccessibilityGranted() bool {
	return C.pc_accessibility_granted() != 0
}

func RequestAccessibility() {
	C.pc_request_accessibility()
}

func ActiveWindowSupported() bool    { return true }
func MicrophoneInUseSupported() bool { return true }
func AudioOutputSupported() bool     { return true }

func takeCString(value *C.char) string {
	if value == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(value))
	return C.GoString(value)
}
