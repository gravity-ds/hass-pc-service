package platform

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/distatus/battery"
	"github.com/gravity-ds/hass-pc-service/agent/internal/state"
)

var (
	user32           = syscall.NewLazyDLL("user32.dll")
	kernel32         = syscall.NewLazyDLL("kernel32.dll")
	procLastInput    = user32.NewProc("GetLastInputInfo")
	procGetTickCount = kernel32.NewProc("GetTickCount")
)

type lastInputInfo struct {
	CbSize uint32
	DwTime uint32
}

func Actions() []string {
	return []string{"lock", "sleep", "shutdown", "restart", "logout"}
}

func IdleSeconds() (float64, bool) {
	var info lastInputInfo
	info.CbSize = uint32(unsafe.Sizeof(info))
	ok, _, _ := procLastInput.Call(uintptr(unsafe.Pointer(&info)))
	if ok == 0 {
		return 0, false
	}
	tick, _, _ := procGetTickCount.Call()
	idleMs := uint32(tick) - info.DwTime
	return float64(idleMs) / 1000.0, true
}

func Locked() (bool, bool) { return false, false }

func DisplayOn() (bool, bool) { return false, false }

func Battery() (*state.Battery, bool) {
	batt, err := battery.Get(0)
	if err != nil || batt == nil {
		return nil, false
	}
	percent := 0.0
	if batt.Full > 0 {
		percent = batt.Current / batt.Full * 100
	}
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}
	return &state.Battery{Percent: percent, State: batt.State.String()}, true
}

func Volume() (*state.Volume, bool) { return nil, false }

func SetVolume(level int) error {
	return fmt.Errorf("volume control is not implemented on Windows yet")
}

func SetMute(muted bool) error { return fmt.Errorf("mute control is not implemented on Windows yet") }

func Perform(action string, params map[string]any) error {
	switch action {
	case "lock":
		_, err := run("rundll32.exe", "user32.dll,LockWorkStation")
		return err
	case "sleep":
		_, err := run("rundll32.exe", "powrprof.dll,SetSuspendState", "0,1,0")
		return err
	case "shutdown":
		_, err := run("shutdown.exe", "/s", "/t", "0")
		return err
	case "restart":
		_, err := run("shutdown.exe", "/r", "/t", "0")
		return err
	case "logout":
		_, err := run("shutdown.exe", "/l")
		return err
	case "set_volume":
		level, ok := intParam(params, "value")
		if !ok {
			return fmt.Errorf("set_volume: missing or invalid value")
		}
		return SetVolume(level)
	case "set_mute":
		muted, ok := boolParam(params, "muted")
		if !ok {
			return fmt.Errorf("set_mute: missing or invalid muted")
		}
		return SetMute(muted)
	default:
		return fmt.Errorf("unsupported action %q", action)
	}
}

func Notify(title, message string) error {
	return fmt.Errorf("notifications are not implemented on Windows yet")
}

func run(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.CombinedOutput()
	if ctx.Err() == context.DeadlineExceeded {
		return "", fmt.Errorf("%s timed out", name)
	}
	if err != nil {
		text := strings.TrimSpace(string(out))
		if text == "" {
			return "", fmt.Errorf("%s: %w", name, err)
		}
		return "", fmt.Errorf("%s: %w: %s", name, err, text)
	}
	return string(out), nil
}

func intParam(params map[string]any, key string) (int, bool) {
	value, ok := params[key]
	if !ok {
		return 0, false
	}
	switch v := value.(type) {
	case float64:
		return int(v), true
	case int:
		return v, true
	case string:
		n, err := strconv.Atoi(v)
		return n, err == nil
	default:
		return 0, false
	}
}

func boolParam(params map[string]any, key string) (bool, bool) {
	value, ok := params[key]
	if !ok {
		return false, false
	}
	switch v := value.(type) {
	case bool:
		return v, true
	case string:
		b, err := strconv.ParseBool(v)
		return b, err == nil
	default:
		return false, false
	}
}
