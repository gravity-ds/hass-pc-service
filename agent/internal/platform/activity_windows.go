package platform

func ActiveWindow(includeTitle bool) (WindowInfo, bool) {
	return WindowInfo{}, false
}

func MicrophoneInUse() (bool, bool) { return false, false }

func AudioOutput() (*AudioDevice, bool) { return nil, false }

func AccessibilityGranted() bool { return true }

func RequestAccessibility() {}

func ActiveWindowSupported() bool    { return false }
func MicrophoneInUseSupported() bool { return false }
func AudioOutputSupported() bool     { return false }
