package platform

import "github.com/gravity-ds/hass-pc-service/agent/internal/state"

// WakeOnLANSupported is not implemented on Linux yet.
func WakeOnLANSupported() bool { return false }

// WakeOnLANInfo is not implemented on Linux yet.
func WakeOnLANInfo() (*state.WakeOnLAN, bool) { return nil, false }
