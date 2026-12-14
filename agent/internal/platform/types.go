package platform

// WindowInfo is the current foreground window.
type WindowInfo struct {
	AppName string
	AppID   string
	Title   string
	PID     int32

	Fullscreen           bool
	AccessibilityGranted bool
}

// AudioDevice describes one output device (or the default one).
type AudioDevice struct {
	ID         string
	Name       string
	Transport  string
	Headphones bool
	Default    bool
}

// NetworkInfo describes the active physical network.
type NetworkInfo struct {
	Type      string
	Interface string
	SSID      string
	Gateway   string
	VPN       bool
}
