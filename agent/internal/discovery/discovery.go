// Package discovery advertises the agent over mDNS so Home Assistant can offer
// it as a discovered integration instead of asking for a host address.
package discovery

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/libp2p/zeroconf/v2"
)

const (
	// ServiceType is the DNS-SD service the integration listens for.
	ServiceType = "_pcagent._tcp"
	domain      = "local."
)

// Options describe one advertised agent.
type Options struct {
	Name       string
	DeviceID   string
	Version    string
	APIVersion int
	Port       int
	UIPort     int
}

// Advertise registers the service until ctx is cancelled. It never blocks the
// caller and only logs failures: discovery is a convenience, not a requirement.
func Advertise(ctx context.Context, logger *slog.Logger, options Options) {
	if options.Port <= 0 {
		return
	}
	instance := options.Name
	if instance == "" {
		instance = "PC Agent"
	}
	txt := []string{
		"device_id=" + options.DeviceID,
		"name=" + options.Name,
		"version=" + options.Version,
		fmt.Sprintf("api_version=%d", options.APIVersion),
		fmt.Sprintf("ui_port=%d", options.UIPort),
	}

	go func() {
		server, err := zeroconf.Register(instance, ServiceType, domain, options.Port, txt, nil)
		if err != nil {
			logger.Warn("mDNS advertisement failed", "error", err)
			return
		}
		logger.Info("advertising over mDNS", "service", ServiceType, "name", instance, "port", options.Port)
		<-ctx.Done()
		server.Shutdown()
	}()
}
