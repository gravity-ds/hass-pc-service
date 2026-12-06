package platform

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

func NetworkInfoSupported() bool { return true }

func GetNetworkInfo() (*NetworkInfo, bool) {
	hardware := hardwarePorts()
	defaults := defaultInterfaces()

	selected := ""
	for _, iface := range defaults {
		if _, ok := hardware[iface]; ok {
			selected = iface
			break
		}
	}
	if selected == "" {
		for iface := range hardware {
			selected = iface
			break
		}
	}
	if selected == "" {
		return nil, false
	}

	info := &NetworkInfo{
		Interface: selected,
		Type:      hardware[selected],
		VPN:       hasVPN(defaults),
	}

	summary, err := run("ipconfig", "getsummary", selected)
	if err == nil {
		for _, line := range strings.Split(summary, "\n") {
			key, value, ok := splitKV(line)
			if !ok {
				continue
			}
			switch key {
			case "InterfaceType":
				switch strings.ToLower(value) {
				case "wifi":
					info.Type = "wifi"
				case "ethernet":
					info.Type = "ethernet"
				}
			case "SSID":
				info.SSID = cleanSSID(value)
			case "Router":
				info.Gateway = value
			}
		}
	}

	if info.Type == "wifi" && info.SSID == "" {
		if out, err := run("networksetup", "-getairportnetwork", selected); err == nil {
			const prefix = "Current Wi-Fi Network:"
			if strings.HasPrefix(out, prefix) {
				info.SSID = strings.TrimSpace(strings.TrimPrefix(out, prefix))
			}
		}
	}

	// macOS 14+ redacts SSID/BSSID for command-line clients without Location
	// Services. The optional SSIDHelper.app owns that permission and writes
	// the current name to a user-only file.
	if info.Type == "wifi" && info.SSID == "" {
		info.SSID = ssidFromHelper()
	}

	return info, true
}

func ssidFromHelper() string {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	raw, err := os.ReadFile(filepath.Join(configDir, "pc-agent", "wifi.json"))
	if err != nil {
		return ""
	}
	var payload struct {
		SSID       string `json:"ssid"`
		Authorized bool   `json:"authorized"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil || !payload.Authorized {
		return ""
	}
	return cleanSSID(payload.SSID)
}

// hardwarePorts maps interface names to wifi/ethernet/other using
// networksetup, which is available without Location Services.
func hardwarePorts() map[string]string {
	out, err := run("networksetup", "-listallhardwareports")
	if err != nil {
		return map[string]string{}
	}
	ports := map[string]string{}
	port := ""
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "Hardware Port:"):
			port = strings.TrimSpace(strings.TrimPrefix(line, "Hardware Port:"))
		case strings.HasPrefix(line, "Device:"):
			device := strings.TrimSpace(strings.TrimPrefix(line, "Device:"))
			if device == "" {
				continue
			}
			lower := strings.ToLower(port)
			switch {
			case strings.Contains(lower, "wi-fi"), strings.Contains(lower, "airport"):
				ports[device] = "wifi"
			case strings.Contains(lower, "ethernet"):
				ports[device] = "ethernet"
			}
		}
	}
	return ports
}

func defaultInterfaces() []string {
	out, err := run("netstat", "-rn", "-f", "inet")
	if err == nil {
		var interfaces []string
		for _, line := range strings.Split(out, "\n") {
			fields := strings.Fields(line)
			if len(fields) < 4 || fields[0] != "default" {
				continue
			}
			iface := fields[len(fields)-1]
			interfaces = append(interfaces, iface)
		}
		if len(interfaces) > 0 {
			return interfaces
		}
	}

	out, err = run("scutil", "--nwi")
	if err == nil {
		for _, line := range strings.Split(out, "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "Network interfaces:") {
				return strings.Fields(strings.TrimPrefix(strings.TrimSpace(line), "Network interfaces:"))
			}
		}
	}
	return nil
}

func hasVPN(interfaces []string) bool {
	for _, iface := range interfaces {
		if strings.HasPrefix(iface, "utun") || strings.HasPrefix(iface, "ipsec") {
			return true
		}
	}
	out, err := run("scutil", "--nwi")
	if err != nil {
		return false
	}
	return strings.Contains(out, "utun") || strings.Contains(out, "ipsec")
}

func splitKV(line string) (string, string, bool) {
	parts := strings.SplitN(line, ":", 2)
	if len(parts) != 2 {
		return "", "", false
	}
	key := strings.TrimSpace(parts[0])
	value := strings.TrimSpace(parts[1])
	if key == "" || value == "" {
		return "", "", false
	}
	return key, value, true
}

func cleanSSID(value string) string {
	value = strings.TrimSpace(value)
	value = strings.Trim(value, `"`)
	if value == "" || strings.EqualFold(value, "<redacted>") {
		return ""
	}
	return value
}
