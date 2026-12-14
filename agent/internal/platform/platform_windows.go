package platform

import (
	"context"
	"encoding/base64"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"github.com/distatus/battery"
	"golang.org/x/sys/windows/registry"

	"github.com/gravity-ds/hass-pc-service/agent/internal/state"
)

const (
	toastAppID        = "PC.Agent"
	toastAppName      = "PC Agent"
	wtsCurrentSession = 0xFFFFFFFF
	wtsSessionInfoEx  = 25
)

var (
	user32                  = syscall.NewLazyDLL("user32.dll")
	kernel32                = syscall.NewLazyDLL("kernel32.dll")
	wtsapi32                = syscall.NewLazyDLL("wtsapi32.dll")
	powrprof                = syscall.NewLazyDLL("powrprof.dll")
	procLastInput           = user32.NewProc("GetLastInputInfo")
	procGetTickCount        = kernel32.NewProc("GetTickCount")
	procLockWork            = user32.NewProc("LockWorkStation")
	procSendMessageTimeoutW = user32.NewProc("SendMessageTimeoutW")
	procSetSuspend          = powrprof.NewProc("SetSuspendState")

	procWTSQuerySessionInformationW = wtsapi32.NewProc("WTSQuerySessionInformationW")
	procWTSFreeMemory               = wtsapi32.NewProc("WTSFreeMemory")
)

type lastInputInfo struct {
	CbSize uint32
	DwTime uint32
}

// wtsInfoExW mirrors WTSINFOEXW at WTSSessionInfoEx level 1. Only the leading
// fields are read; SessionFlags is 0 while the session is locked.
type wtsInfoExW struct {
	Level        uint32
	_            uint32
	SessionID    uint32
	SessionState uint32
	SessionFlags int32
}

func Actions() []string {
	return []string{
		"lock", "sleep", "monitor_off", "logout", "shutdown", "restart",
		"set_volume", "set_mute", "set_audio_output",
		"media_play", "media_pause", "media_stop", "media_next", "media_previous",
		"media_seek", "media_play_preset", "media_play_content",
	}
}

func AudioOutputsSupported() bool { return true }

func AudioOutputs() ([]AudioDevice, bool) {
	devices, err := systemAudioOutputs()
	if err != nil || len(devices) == 0 {
		return nil, false
	}
	return devices, true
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

func Locked() (bool, bool) {
	var buffer unsafe.Pointer
	var size uint32
	ok, _, _ := procWTSQuerySessionInformationW.Call(
		0,
		uintptr(wtsCurrentSession),
		wtsSessionInfoEx,
		uintptr(unsafe.Pointer(&buffer)),
		uintptr(unsafe.Pointer(&size)),
	)
	if ok == 0 || buffer == nil {
		return false, false
	}
	defer procWTSFreeMemory.Call(uintptr(buffer))
	if size < uint32(unsafe.Sizeof(wtsInfoExW{})) {
		return false, false
	}
	info := (*wtsInfoExW)(buffer)
	return info.SessionFlags == 0, true
}

func DisplayOn() (bool, bool) {
	return displayMonitored()
}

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

func Volume() (*state.Volume, bool) {
	volume, err := systemVolume()
	if err != nil || volume == nil {
		return nil, false
	}
	return volume, true
}

func SetVolume(level int) error {
	return setSystemVolume(level)
}

func SetMute(muted bool) error {
	return setSystemMute(muted)
}

func Perform(action string, params map[string]any) error {
	switch action {
	case "lock":
		if result, _, _ := procLockWork.Call(); result == 0 {
			return fmt.Errorf("LockWorkStation failed")
		}
		return nil
	case "sleep":
		// SetSuspendState blocks until the machine resumes, so run it on its
		// own goroutine and answer the API call immediately.
		go func() { procSetSuspend.Call(0, 1, 0) }()
		return nil
	case "monitor_off":
		// WM_SYSCOMMAND / SC_MONITORPOWER / 2 turns the display off. The
		// broadcast is time-limited so one hung window cannot block the API.
		var result uintptr
		const (
			hwndBroadcast      = 0xFFFF
			wmSysCommand       = 0x0112
			scMonitorPower     = 0xF170
			smtoAbortIfHung    = 0x0002
			broadcastTimeoutMS = 1000
		)
		procSendMessageTimeoutW.Call(
			hwndBroadcast,
			wmSysCommand,
			scMonitorPower,
			2,
			smtoAbortIfHung,
			broadcastTimeoutMS,
			uintptr(unsafe.Pointer(&result)),
		)
		return nil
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
	case "set_audio_output":
		id, ok := stringParam(params, "id")
		if !ok || strings.TrimSpace(id) == "" {
			return fmt.Errorf("set_audio_output: missing or invalid id")
		}
		return setSystemAudioOutput(id)
	case "media_play", "media_pause", "media_stop", "media_next", "media_previous",
		"media_seek", "media_play_preset", "media_play_content":
		return mediaCommand(action, params)
	default:
		return fmt.Errorf("unsupported action %q", action)
	}
}

// Notify shows a Windows toast. Toasts need a registered AppUserModelID, which
// is created per user under HKCU on first use; PowerShell's WinRT bridge then
// renders the notification without extra dependencies.
func Notify(title, message string) error {
	if strings.TrimSpace(title) == "" {
		title = toastAppName
	}
	ensureToastAppID()

	script := toastScript(title, message)
	encoded := base64.StdEncoding.EncodeToString(utf16LEBytes(script))
	_, err := run("powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-EncodedCommand", encoded)
	return err
}

func ensureToastAppID() {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Classes\AppUserModelId\`+toastAppID, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer key.Close()
	_ = key.SetStringValue("DisplayName", toastAppName)
}

func toastScript(title, message string) string {
	xml := fmt.Sprintf(
		`<toast><visual><binding template="ToastGeneric"><text>%s</text><text>%s</text></binding></visual></toast>`,
		xmlEscape(title),
		xmlEscape(message),
	)
	xml = strings.ReplaceAll(xml, "'", "''")
	return `[Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType=WindowsRuntime] > $null` + "\n" +
		`[Windows.Data.Xml.Dom.XmlDocument, Windows.Data.Xml.Dom.XmlDocument, ContentType=WindowsRuntime] > $null` + "\n" +
		`$document = New-Object Windows.Data.Xml.Dom.XmlDocument` + "\n" +
		`$document.LoadXml('` + xml + `')` + "\n" +
		`$toast = New-Object Windows.UI.Notifications.ToastNotification $document` + "\n" +
		`[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier('` + toastAppID + `').Show($toast)` + "\n"
}

func xmlEscape(value string) string {
	replacer := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&apos;",
	)
	return replacer.Replace(value)
}

func utf16LEBytes(value string) []byte {
	units := utf16.Encode([]rune(value))
	out := make([]byte, 0, len(units)*2)
	for _, unit := range units {
		out = append(out, byte(unit), byte(unit>>8))
	}
	return out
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
