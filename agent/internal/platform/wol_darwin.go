package platform

import (
	"strconv"
	"strings"

	"github.com/gravity-ds/hass-pc-service/agent/internal/state"
)

// WakeOnLANSupported reports whether the agent can describe how to wake this
// Mac. The magic packet itself is sent by Home Assistant.
func WakeOnLANSupported() bool { return true }

// WakeOnLANInfo returns the primary interface's MAC, broadcast address and
// whether "Wake for network access" (womp) is enabled.
func WakeOnLANInfo() (*state.WakeOnLAN, bool) {
	iface := defaultRouteInterface()
	if iface == "" {
		return nil, false
	}
	mac := interfaceMAC(iface)
	if mac == "" {
		return nil, false
	}
	return &state.WakeOnLAN{
		Supported: true,
		Enabled:   wakeOnLANEnabled(),
		MAC:       mac,
		Interface: iface,
		Broadcast: interfaceBroadcast(iface),
	}, true
}

func defaultRouteInterface() string {
	out, err := run("route", "-n", "get", "default")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(out, "\n") {
		key, value, ok := splitKV(line)
		if ok && strings.EqualFold(key, "interface") {
			return value
		}
	}
	return ""
}

func interfaceMAC(iface string) string {
	out, err := run("ifconfig", iface)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "ether" {
			return strings.ToUpper(fields[1])
		}
	}
	return ""
}

func interfaceBroadcast(iface string) string {
	out, err := run("ifconfig", iface)
	if err != nil {
		return "255.255.255.255"
	}
	var address uint32
	var mask uint32
	hasAddress := false
	hasMask := false
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] != "inet" {
			continue
		}
		for index := 1; index < len(fields); index++ {
			switch fields[index] {
			case "broadcast":
				if index+1 < len(fields) && strings.Count(fields[index+1], ".") == 3 {
					return fields[index+1]
				}
			case "netmask":
				if index+1 < len(fields) {
					if value, err := parseIPv4(fields[index+1]); err == nil {
						mask = value
						hasMask = true
					}
				}
			default:
				if !hasAddress && strings.Count(fields[index], ".") == 3 {
					if value, err := parseIPv4(fields[index]); err == nil {
						address = value
						hasAddress = true
					}
				}
			}
		}
		if hasAddress && hasMask {
			broadcast := address | ^mask
			return formatIPv4(broadcast)
		}
	}
	return "255.255.255.255"
}

func parseIPv4(value string) (uint32, error) {
	if strings.HasPrefix(strings.ToLower(value), "0x") {
		parsed, err := strconv.ParseUint(value[2:], 16, 32)
		return uint32(parsed), err
	}
	parts := strings.Split(value, ".")
	if len(parts) != 4 {
		return 0, strconv.ErrSyntax
	}
	var result uint32
	for _, part := range parts {
		number, err := strconv.Atoi(part)
		if err != nil || number < 0 || number > 255 {
			return 0, strconv.ErrSyntax
		}
		result = result<<8 | uint32(number)
	}
	return result, nil
}

func formatIPv4(value uint32) string {
	return strconv.Itoa(int(value>>24)) + "." +
		strconv.Itoa(int((value>>16)&0xFF)) + "." +
		strconv.Itoa(int((value>>8)&0xFF)) + "." +
		strconv.Itoa(int(value&0xFF))
}

func wakeOnLANEnabled() bool {
	out, err := run("pmset", "-g")
	if err != nil {
		return false
	}
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "womp" {
			return fields[1] == "1"
		}
	}
	return false
}
