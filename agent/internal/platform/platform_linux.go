package platform

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/distatus/battery"
	"github.com/gravity-ds/hass-pc-service/agent/internal/state"
)

func Actions() []string {
	return []string{"lock", "sleep", "monitor_off", "shutdown", "restart"}
}

func IdleSeconds() (float64, bool) { return 0, false }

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

func SetVolume(level int) error { return fmt.Errorf("volume control is not implemented on Linux yet") }

func SetMute(muted bool) error { return fmt.Errorf("mute control is not implemented on Linux yet") }

func Perform(action string, params map[string]any) error {
	switch action {
	case "lock":
		_, err := run("loginctl", "lock-session")
		return err
	case "sleep":
		_, err := run("systemctl", "suspend")
		return err
	case "shutdown":
		_, err := run("systemctl", "poweroff")
		return err
	case "restart":
		_, err := run("systemctl", "reboot")
		return err
	case "monitor_off":
		_, err := run("xset", "dpms", "force", "off")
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
	if strings.TrimSpace(title) == "" {
		title = "PC Agent"
	}
	_, err := run("notify-send", title, message)
	return err
}

func run(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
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
