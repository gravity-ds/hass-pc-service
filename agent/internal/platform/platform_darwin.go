package platform

/*
#cgo LDFLAGS: -framework CoreGraphics -framework CoreFoundation
#include <CoreGraphics/CoreGraphics.h>
#include <CoreFoundation/CoreFoundation.h>
#include <stdbool.h>

extern CFDictionaryRef CGSessionCopyCurrentDictionary(void);

static double pc_idle_seconds(void) {
	return CGEventSourceSecondsSinceLastEventType(kCGEventSourceStateCombinedSessionState, kCGAnyInputEventType);
}

static bool pc_screen_locked(void) {
	CFDictionaryRef dict = CGSessionCopyCurrentDictionary();
	if (dict == NULL) {
		return false;
	}
	bool locked = false;
	CFBooleanRef value = (CFBooleanRef)CFDictionaryGetValue(dict, CFSTR("CGSSessionScreenIsLocked"));
	if (value != NULL) {
		locked = CFBooleanGetValue(value);
	}
	CFRelease(dict);
	return locked;
}

static bool pc_display_asleep(void) {
	return CGDisplayIsAsleep(CGMainDisplayID());
}
*/
import "C"

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/gravity-ds/hass-pc-service/agent/internal/state"
)

// Actions returns the actions this platform can perform.
func Actions() []string {
	return []string{
		"lock", "sleep", "monitor_off", "logout", "shutdown", "restart",
		"set_volume", "set_mute", "set_audio_output",
		"media_play", "media_pause", "media_stop", "media_next", "media_previous",
		"media_seek", "media_play_preset", "media_play_content",
	}
}

func IdleSeconds() (float64, bool) {
	return float64(C.pc_idle_seconds()), true
}

func Locked() (bool, bool) {
	return bool(C.pc_screen_locked()), true
}

func DisplayOn() (bool, bool) {
	return !bool(C.pc_display_asleep()), true
}

func Battery() (*state.Battery, bool) {
	out, err := run("pmset", "-g", "batt")
	if err != nil {
		return nil, false
	}
	for _, line := range strings.Split(out, "\n") {
		if !strings.Contains(line, "%") {
			continue
		}
		fields := strings.Split(line, ";")
		if len(fields) < 2 {
			continue
		}
		percent := -1
		for _, field := range strings.Fields(fields[0]) {
			field = strings.TrimSuffix(field, "%")
			if value, err := strconv.Atoi(field); err == nil {
				percent = value
				break
			}
		}
		if percent < 0 {
			continue
		}
		rawState := strings.ToLower(strings.TrimSpace(fields[1]))
		stateName := "Unknown"
		switch {
		case rawState == "charging":
			stateName = "Charging"
		case rawState == "discharging":
			stateName = "Discharging"
		case rawState == "charged":
			stateName = "Charged"
		case rawState == "finishing charge":
			stateName = "Finishing charge"
		case rawState == "ac attached":
			stateName = "AC attached"
		case rawState == "not charging":
			stateName = "Not charging"
		}
		return &state.Battery{Percent: float64(percent), State: stateName}, true
	}
	return nil, false
}

func Volume() (*state.Volume, bool) {
	out, err := run("osascript", "-e", "output volume of (get volume settings)")
	if err != nil {
		return nil, false
	}
	level, err := strconv.Atoi(strings.TrimSpace(out))
	if err != nil || level < 0 || level > 100 {
		return nil, false
	}
	muted := false
	if raw, err := run("osascript", "-e", "output muted of (get volume settings)"); err == nil {
		muted = strings.EqualFold(strings.TrimSpace(raw), "true")
	}
	return &state.Volume{Level: level, Muted: muted}, true
}

func SetVolume(level int) error {
	if level < 0 {
		level = 0
	}
	if level > 100 {
		level = 100
	}
	_, err := run("osascript", "-e", fmt.Sprintf("set volume output volume %d", level))
	return err
}

func SetMute(muted bool) error {
	value := "false"
	if muted {
		value = "true"
	}
	_, err := run("osascript", "-e", "set volume output muted "+value)
	return err
}

func Perform(action string, params map[string]any) error {
	switch action {
	case "lock":
		return lockSession()
	case "sleep":
		_, err := run("pmset", "sleepnow")
		return err
	case "monitor_off":
		_, err := run("pmset", "displaysleepnow")
		return err
	case "logout":
		_, err := run("osascript", "-e", `tell application "System Events" to log out`)
		return err
	case "shutdown":
		_, err := run("osascript", "-e", `tell application "System Events" to shut down`)
		return err
	case "restart":
		_, err := run("osascript", "-e", `tell application "System Events" to restart`)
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
	case "set_audio_output":
		id, ok := stringParam(params, "id")
		if !ok || strings.TrimSpace(id) == "" {
			return fmt.Errorf("set_audio_output: missing or invalid id")
		}
		return setAudioOutput(id)
	case "media_play", "media_pause", "media_stop", "media_next", "media_previous",
		"media_seek", "media_play_preset", "media_play_content":
		return mediaCommand(action, params)
	default:
		return fmt.Errorf("unsupported action %q", action)
	}
}

func Notify(title, message string) error {
	if strings.TrimSpace(title) == "" {
		title = "PC Agent"
	}
	script := fmt.Sprintf(`display notification "%s" with title "%s"`, appleScriptString(message), appleScriptString(title))
	_, err := run("osascript", "-e", script)
	return err
}

func lockSession() error {
	const cgSession = "/System/Library/CoreServices/Menu Extras/User.menu/Contents/Resources/CGSession"
	if _, err := os.Stat(cgSession); err == nil {
		if _, err := run(cgSession, "-suspend"); err == nil {
			return nil
		}
	}
	_, err := run("pmset", "displaysleepnow")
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

func capitalize(value string) string {
	if value == "" {
		return value
	}
	return strings.ToUpper(value[:1]) + value[1:]
}

func appleScriptString(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `"`, `\"`)
	return value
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
