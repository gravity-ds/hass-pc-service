package platform

import (
	"errors"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	ifTypeEthernet = 6
	ifTypeWiFi     = 71
	ifTypeLoopback = 24
	ifTypeTunnel   = 131
)

func NetworkInfoSupported() bool { return true }

type adapterSummary struct {
	name    string
	kind    string
	gateway string
	metric  uint32
	vpn     bool
	hasAddr bool
	operUp  bool
	ifType  uint32
}

func GetNetworkInfo() (*NetworkInfo, bool) {
	adapters, err := adapterAddresses()
	if err != nil {
		return nil, false
	}

	info := &NetworkInfo{}
	var best *adapterSummary
	for _, adapter := range adapters {
		summary := summariseAdapter(adapter)
		if summary.vpn {
			info.VPN = true
		}
		if !summary.operUp || summary.ifType == ifTypeLoopback || summary.ifType == ifTypeTunnel {
			continue
		}
		if summary.name == "" {
			continue
		}
		if best == nil || betterAdapter(summary, best) {
			best = summary
		}
	}
	if best == nil {
		return nil, false
	}

	info.Interface = best.name
	info.Type = best.kind
	info.Gateway = best.gateway
	if info.Type == "wifi" {
		info.SSID = wifiSSID()
	}
	return info, true
}

func summariseAdapter(adapter *windows.IpAdapterAddresses) *adapterSummary {
	summary := &adapterSummary{
		name:    windows.UTF16PtrToString(adapter.FriendlyName),
		ifType:  adapter.IfType,
		operUp:  adapter.OperStatus == windows.IfOperStatusUp,
		metric:  adapter.Ipv4Metric,
		hasAddr: adapter.FirstUnicastAddress != nil,
	}
	switch adapter.IfType {
	case ifTypeWiFi:
		summary.kind = "wifi"
	case ifTypeEthernet:
		summary.kind = "ethernet"
	case ifTypeTunnel:
		summary.kind = "vpn"
	default:
		summary.kind = "other"
	}
	summary.vpn = adapter.IfType == ifTypeTunnel && tunnelIsVPN(adapter)
	if gateway := adapter.FirstGatewayAddress; gateway != nil {
		if ip := gateway.Address.IP(); ip != nil && !ip.IsUnspecified() {
			summary.gateway = ip.String()
		}
	}
	return summary
}

// tunnelIsVPN filters out the IPv6 transition adapters Windows keeps
// installed. A real VPN tunnel is up and owns a routable IPv4 address.
func tunnelIsVPN(adapter *windows.IpAdapterAddresses) bool {
	if adapter.OperStatus != windows.IfOperStatusUp {
		return false
	}
	name := strings.ToLower(windows.UTF16PtrToString(adapter.FriendlyName))
	for _, skip := range []string{"teredo", "isatap", "6to4", "ipv6 transition", "pseudo"} {
		if strings.Contains(name, skip) {
			return false
		}
	}
	for address := adapter.FirstUnicastAddress; address != nil; address = address.Next {
		ip := address.Address.IP()
		if ip == nil || ip.To4() == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
			continue
		}
		return true
	}
	return false
}

func betterAdapter(candidate, current *adapterSummary) bool {
	candidateHasGateway := candidate.gateway != ""
	currentHasGateway := current.gateway != ""
	if candidateHasGateway != currentHasGateway {
		return candidateHasGateway
	}
	if candidate.metric != current.metric {
		if candidate.metric == 0 {
			return false
		}
		if current.metric == 0 {
			return true
		}
		return candidate.metric < current.metric
	}
	return candidate.kind == "wifi" && current.kind != "wifi"
}

func adapterAddresses() ([]*windows.IpAdapterAddresses, error) {
	flags := uint32(windows.GAA_FLAG_INCLUDE_GATEWAYS)
	var size uint32
	err := windows.GetAdaptersAddresses(windows.AF_UNSPEC, flags, 0, nil, &size)
	if size == 0 {
		if err == nil {
			return nil, errors.New("no network adapters")
		}
		return nil, err
	}
	buffer := make([]byte, size)
	first := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buffer[0]))
	if err := windows.GetAdaptersAddresses(windows.AF_UNSPEC, flags, 0, first, &size); err != nil {
		return nil, err
	}
	var adapters []*windows.IpAdapterAddresses
	for adapter := first; adapter != nil; adapter = adapter.Next {
		adapters = append(adapters, adapter)
	}
	return adapters, nil
}

// wifiSSID reads the joined network from netsh. The console is switched to
// UTF-8 first so SSIDs with non-ASCII characters survive.
func wifiSSID() string {
	out, err := run("cmd", "/c", "chcp 65001 >nul & netsh wlan show interfaces")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(out, "\n") {
		key, value, ok := splitKV(line)
		if !ok || !strings.EqualFold(key, "SSID") {
			continue
		}
		if value == "" {
			return ""
		}
		return value
	}
	return ""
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
