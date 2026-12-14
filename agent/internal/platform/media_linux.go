package platform

import (
	"errors"

	"github.com/gravity-ds/hass-pc-service/agent/internal/state"
)

// MediaSupported is not implemented on Linux yet.
func MediaSupported() bool { return false }

// MediaSnapshot is not implemented on Linux yet.
func MediaSnapshot() (*state.Media, bool) { return nil, false }

// MediaArtwork is not implemented on Linux yet.
func MediaArtwork(string) ([]byte, string, error) {
	return nil, "", errors.New("media artwork is not supported on Linux")
}

// AudioOutputsSupported is not implemented on Linux yet.
func AudioOutputsSupported() bool { return false }

// AudioOutputs is not implemented on Linux yet.
func AudioOutputs() ([]AudioDevice, bool) { return nil, false }
