package platform

import (
	"math"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"github.com/go-ole/go-ole"
	"github.com/moutend/go-wca/pkg/wca"

	"github.com/gravity-ds/hass-pc-service/agent/internal/state"
)

// Windows Core Audio adapters. The collector probes these on the slow cadence,
// so every call opens a short-lived COM apartment and a fresh endpoint instead
// of caching a device that may have been unplugged.
const (
	formFactorHeadphones     = 3
	formFactorHeadset        = 5
	formFactorDigitalDisplay = 9
)

func withCOM(fn func() error) error {
	done := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if err := ole.CoInitializeEx(0, ole.COINIT_MULTITHREADED); err != nil {
			done <- err
			return
		}
		defer ole.CoUninitialize()
		done <- fn()
	}()
	return <-done
}

func withDefaultEndpoint(dataFlow uint32, fn func(*wca.IMMDevice) error) error {
	return withCOM(func() error {
		var enumerator *wca.IMMDeviceEnumerator
		if err := wca.CoCreateInstance(wca.CLSID_MMDeviceEnumerator, 0, wca.CLSCTX_INPROC_SERVER, wca.IID_IMMDeviceEnumerator, &enumerator); err != nil {
			return err
		}
		defer enumerator.Release()

		var device *wca.IMMDevice
		if err := enumerator.GetDefaultAudioEndpoint(dataFlow, wca.DEVICE_STATE_ACTIVE, &device); err != nil {
			return err
		}
		defer device.Release()
		return fn(device)
	})
}

func endpointVolume(device *wca.IMMDevice) (*wca.IAudioEndpointVolume, error) {
	var volume *wca.IAudioEndpointVolume
	if err := device.Activate(wca.IID_IAudioEndpointVolume, wca.CLSCTX_INPROC_SERVER, nil, &volume); err != nil {
		return nil, err
	}
	return volume, nil
}

func systemVolume() (*state.Volume, error) {
	out := &state.Volume{}
	err := withDefaultEndpoint(wca.ERender, func(device *wca.IMMDevice) error {
		volume, err := endpointVolume(device)
		if err != nil {
			return err
		}
		defer volume.Release()

		var scalar float32
		if err := volume.GetMasterVolumeLevelScalar(&scalar); err != nil {
			return err
		}
		muted, err := endpointMuted(volume)
		if err != nil {
			return err
		}
		out.Level = clampPercent(int(math.Round(float64(scalar) * 100)))
		out.Muted = muted
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func setSystemVolume(level int) error {
	scalar := float32(clampPercent(level)) / 100
	return withDefaultEndpoint(wca.ERender, func(device *wca.IMMDevice) error {
		volume, err := endpointVolume(device)
		if err != nil {
			return err
		}
		defer volume.Release()
		return setEndpointVolumeScalar(volume, scalar)
	})
}

func setSystemMute(muted bool) error {
	return withDefaultEndpoint(wca.ERender, func(device *wca.IMMDevice) error {
		volume, err := endpointVolume(device)
		if err != nil {
			return err
		}
		defer volume.Release()
		return setEndpointMute(volume, muted)
	})
}

// GetMute/SetMute are called through the vtable directly: the upstream wrapper
// marshals BOOL as a Go bool, which is one byte instead of four. S_FALSE (1) is
// also a success — Windows returns it when the value did not change.
func endpointMuted(volume *wca.IAudioEndpointVolume) (bool, error) {
	var muted int32
	hr, _, _ := syscall.Syscall(
		volume.VTable().GetMute,
		2,
		uintptr(unsafe.Pointer(volume)),
		uintptr(unsafe.Pointer(&muted)),
		0,
	)
	if comFailed(hr) {
		return false, ole.NewError(hr)
	}
	return muted != 0, nil
}

func setEndpointMute(volume *wca.IAudioEndpointVolume, muted bool) error {
	value := uintptr(0)
	if muted {
		value = 1
	}
	hr, _, _ := syscall.Syscall(
		volume.VTable().SetMute,
		3,
		uintptr(unsafe.Pointer(volume)),
		value,
		0,
	)
	if comFailed(hr) {
		return ole.NewError(hr)
	}
	return nil
}

func setEndpointVolumeScalar(volume *wca.IAudioEndpointVolume, level float32) error {
	hr, _, _ := syscall.Syscall(
		volume.VTable().SetMasterVolumeLevelScalar,
		3,
		uintptr(unsafe.Pointer(volume)),
		uintptr(math.Float32bits(level)),
		0,
	)
	if comFailed(hr) {
		return ole.NewError(hr)
	}
	return nil
}

func comFailed(hr uintptr) bool { return int32(hr) < 0 }

func systemAudioOutput() (*AudioDevice, error) {
	out := &AudioDevice{}
	err := withDefaultEndpoint(wca.ERender, func(device *wca.IMMDevice) error {
		var store *wca.IPropertyStore
		if err := device.OpenPropertyStore(wca.STGM_READ, &store); err != nil {
			return err
		}
		defer store.Release()

		name := propertyString(store, &wca.PKEY_Device_FriendlyName)
		formFactor := propertyUint32(store, &wca.PKEY_AudioEndpoint_FormFactor)
		out.Name = name
		out.Transport, out.Headphones = classifyAudioOutput(name, formFactor)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if out.Name == "" {
		return nil, nil
	}
	return out, nil
}

func propertyString(store *wca.IPropertyStore, key *wca.PROPERTYKEY) string {
	var value wca.PROPVARIANT
	if err := store.GetValue(key, &value); err != nil {
		return ""
	}
	if value.VT != ole.VT_LPWSTR {
		return ""
	}
	return strings.TrimSpace(value.String())
}

func propertyUint32(store *wca.IPropertyStore, key *wca.PROPERTYKEY) uint32 {
	var value wca.PROPVARIANT
	if err := store.GetValue(key, &value); err != nil {
		return 0
	}
	if value.VT != ole.VT_UI4 {
		return 0
	}
	return uint32(value.Val)
}

// classifyAudioOutput maps a device name and Windows form factor to the
// transport/headphones pair the integration already understands.
func classifyAudioOutput(name string, formFactor uint32) (string, bool) {
	lower := strings.ToLower(name)
	headphones := formFactor == formFactorHeadphones || formFactor == formFactorHeadset
	for _, needle := range []string{"headphone", "headset", "airpods", "earbuds", "earphone", "buds", "beats"} {
		if strings.Contains(lower, needle) {
			headphones = true
			break
		}
	}

	switch {
	case strings.Contains(lower, "bluetooth"):
		// Bluetooth audio endpoints are headsets or headphones in practice.
		return "bluetooth", true
	case formFactor == formFactorDigitalDisplay, strings.Contains(lower, "hdmi"):
		return "hdmi", false
	case strings.Contains(lower, "displayport"):
		return "displayport", false
	case strings.Contains(lower, "usb"):
		return "usb", headphones
	default:
		return "built-in", headphones
	}
}

func clampPercent(value int) int {
	if value < 0 {
		return 0
	}
	if value > 100 {
		return 100
	}
	return value
}
