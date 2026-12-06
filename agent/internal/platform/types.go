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

// AudioDevice describes the default output device.
type AudioDevice struct {
	Name       string
	Transport  string
	Headphones bool
}

// NetworkInfo describes the active physical network.
type NetworkInfo struct {
	Type      string
	Interface string
	SSID      string
	Gateway   string
	VPN       bool
}
