package platform

import (
	"fmt"
	"net"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/gravity-ds/hass-pc-service/agent/internal/state"
)

// WakeOnLANSupported reports whether the agent can describe how to wake this
// machine. The magic packet itself is sent by Home Assistant: a powered-off PC
// cannot wake itself.
func WakeOnLANSupported() bool { return true }

// WakeOnLANInfo returns the primary physical adapter's MAC, broadcast address
// and whether Wake on Magic Packet is enabled in its NDIS settings.
func WakeOnLANInfo() (*state.WakeOnLAN, bool) {
	adapters, err := adapterAddresses()
	if err != nil {
		return nil, false
	}
	var best *windows.IpAdapterAddresses
	for _, adapter := range adapters {
		if adapter.OperStatus != windows.IfOperStatusUp || adapter.PhysicalAddressLength < 6 {
			continue
		}
		if adapter.IfType != ifTypeEthernet && adapter.IfType != ifTypeWiFi {
			continue
		}
		if best == nil || betterWakeAdapter(adapter, best) {
			best = adapter
		}
	}
	if best == nil {
		return nil, false
	}
	mac := formatMAC(best.PhysicalAddress[:best.PhysicalAddressLength])
	if mac == "" {
		return nil, false
	}
	name := windows.UTF16PtrToString(best.FriendlyName)
	adapterName := ""
	if best.AdapterName != nil {
		adapterName = windows.BytePtrToString(best.AdapterName)
	}
	return &state.WakeOnLAN{
		Supported: true,
		Enabled:   wakeOnMagicPacketEnabled(adapterName),
		MAC:       mac,
		Interface: name,
		Broadcast: adapterBroadcast(best),
	}, true
}

func betterWakeAdapter(candidate, current *windows.IpAdapterAddresses) bool {
	candidateGateway := candidate.FirstGatewayAddress != nil
	currentGateway := current.FirstGatewayAddress != nil
	if candidateGateway != currentGateway {
		return candidateGateway
	}
	if candidate.IfType != current.IfType {
		// Prefer wired Ethernet when both are up.
		return candidate.IfType == ifTypeEthernet
	}
	if candidate.Ipv4Metric != current.Ipv4Metric {
		if candidate.Ipv4Metric == 0 {
			return false
		}
		if current.Ipv4Metric == 0 {
			return true
		}
		return candidate.Ipv4Metric < current.Ipv4Metric
	}
	return false
}

func formatMAC(address []byte) string {
	if len(address) < 6 {
		return ""
	}
	parts := make([]string, 6)
	for index := 0; index < 6; index++ {
		parts[index] = fmt.Sprintf("%02X", address[index])
	}
	return strings.Join(parts, ":")
}

// adapterBroadcast derives the IPv4 subnet broadcast address from the first
// IPv4 unicast address and its prefix length.
func adapterBroadcast(adapter *windows.IpAdapterAddresses) string {
	for unicast := adapter.FirstUnicastAddress; unicast != nil; unicast = unicast.Next {
		ip := unicast.Address.IP()
		if ip == nil {
			continue
		}
		ipv4 := ip.To4()
		if ipv4 == nil {
			continue
		}
		prefix := int(unicast.OnLinkPrefixLength)
		if prefix <= 0 || prefix > 32 {
			continue
		}
		address := uint32(ipv4[0])<<24 | uint32(ipv4[1])<<16 | uint32(ipv4[2])<<8 | uint32(ipv4[3])
		var mask uint32
		if prefix == 32 {
			mask = ^uint32(0)
		} else {
			mask = ^uint32(0) << (32 - prefix)
		}
		broadcast := address | ^mask
		return net.IPv4(byte(broadcast>>24), byte(broadcast>>16), byte(broadcast>>8), byte(broadcast)).String()
	}
	return "255.255.255.255"
}

// wakeOnMagicPacketEnabled reads the adapter's NDIS "Wake on Magic Packet"
// setting from the network class registry key. It is best-effort: a missing
// value means the adapter has not enabled WoL.
func wakeOnMagicPacketEnabled(adapterName string) bool {
	if adapterName == "" {
		return false
	}
	const classPath = `SYSTEM\CurrentControlSet\Control\Class\{4d36e972-e325-11ce-bfc1-08002be10318}`
	classKey, err := registry.OpenKey(registry.LOCAL_MACHINE, classPath, registry.READ)
	if err != nil {
		return false
	}
	defer classKey.Close()
	names, err := classKey.ReadSubKeyNames(0)
	if err != nil {
		return false
	}
	for _, name := range names {
		sub, err := registry.OpenKey(classKey, name, registry.READ)
		if err != nil {
			continue
		}
		instance, _, instanceErr := sub.GetStringValue("NetCfgInstanceId")
		if instanceErr != nil || !strings.EqualFold(instance, adapterName) {
			sub.Close()
			continue
		}
		value, _, valueErr := sub.GetIntegerValue("*WakeOnMagicPacket")
		sub.Close()
		return valueErr == nil && value != 0
	}
	return false
}
