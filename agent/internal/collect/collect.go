// Package collect samples machine state on a schedule.
package collect

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/mem"
	gnet "github.com/shirou/gopsutil/v4/net"

	"github.com/gravity-ds/hass-pc-service/agent/internal/events"
	"github.com/gravity-ds/hass-pc-service/agent/internal/microphone"
	"github.com/gravity-ds/hass-pc-service/agent/internal/platform"
	"github.com/gravity-ds/hass-pc-service/agent/internal/state"
)

const (
	presenceIdleSeconds = 300
	slowSampleInterval  = 30 * time.Second
	audioSampleInterval = 10 * time.Second
)

// Collector periodically refreshes a state snapshot.
type Collector struct {
	mu          sync.RWMutex
	sampleMu    sync.Mutex
	current     state.State
	logger      *slog.Logger
	prevNet     *gnet.IOCountersStat
	prevNetAt   time.Time
	slowAt      time.Time
	battery     *state.Battery
	volume      *state.Volume
	networkAt   time.Time
	networkInfo platform.NetworkInfo
	networkOK   bool
	forceSlow   atomic.Bool
	mic         *microphone.Monitor

	bus          *events.Bus
	prev         state.State
	initialized  bool
	localSession bool
	windowApp    atomic.Bool
	windowTitle  atomic.Bool
	bundleMu     sync.Mutex
	bundleIDs    map[string]string

	audioOutputs []state.AudioOutput
	audioAt      time.Time
	wol          *state.WakeOnLAN
	wolAt        time.Time
	forceAudio   atomic.Bool
}

func New(
	logger *slog.Logger,
	microphoneEnabled bool,
	windowAppEnabled bool,
	windowTitleEnabled bool,
	bus *events.Bus,
) *Collector {
	collector := &Collector{
		logger:       logger,
		current:      state.State{UpdatedAt: time.Now().UTC()},
		mic:          microphone.New(),
		bus:          bus,
		bundleIDs:    map[string]string{},
		localSession: true,
	}
	if windowTitleEnabled {
		windowAppEnabled = true
	}
	collector.windowApp.Store(windowAppEnabled)
	collector.windowTitle.Store(windowTitleEnabled)
	if microphoneEnabled {
		if err := collector.mic.Start(); err != nil {
			logger.Warn("could not start microphone monitor", "error", err)
		}
	}
	return collector
}

// NewHostCollector samples machine-wide metrics only. Session-bound values
// (window, audio, lock, display, microphone) come from the interactive helper.
func NewHostCollector(logger *slog.Logger, bus *events.Bus) *Collector {
	return &Collector{
		logger:       logger,
		current:      state.State{UpdatedAt: time.Now().UTC()},
		bus:          bus,
		bundleIDs:    map[string]string{},
		localSession: false,
	}
}

// SetWindowTracking updates the privacy mode for active window collection.
func (c *Collector) SetWindowTracking(appEnabled, titleEnabled bool) {
	if titleEnabled {
		appEnabled = true
	}
	c.windowApp.Store(appEnabled)
	c.windowTitle.Store(titleEnabled)
}

// WindowTrackingStatus reports the current tracking mode and accessibility.
func (c *Collector) WindowTrackingStatus() (bool, bool, bool) {
	return c.windowApp.Load(), c.windowTitle.Load(), platform.AccessibilityGranted()
}

// RequestAccessibility asks macOS to show the Accessibility permission prompt.
func (c *Collector) RequestAccessibility() { platform.RequestAccessibility() }

// AccessibilityGranted reports whether window titles can be read.
func (c *Collector) AccessibilityGranted() bool { return platform.AccessibilityGranted() }

func (c *Collector) MicrophoneRunning() bool { return c.mic.Running() }

// MicrophoneSupported reports whether this build can capture audio.
func (c *Collector) MicrophoneSupported() bool { return microphone.Supported() }

// MicrophoneStatus returns whether capture is running and the last error.
func (c *Collector) MicrophoneStatus() (bool, string) {
	if c.mic == nil {
		return false, ""
	}
	return c.mic.Running(), c.mic.Error()
}

// MicrophoneLevel returns the current live level, independent of the slow
// state sampler. This is used by the integration's fast microphone poll.
func (c *Collector) MicrophoneLevel() (*state.Microphone, bool) {
	if c.mic == nil {
		return nil, false
	}
	level, dbfs, ok := c.mic.Levels()
	if !ok {
		return nil, false
	}
	return &state.Microphone{
		LevelPercent: round(level, 1),
		DBFS:         round(dbfs, 1),
	}, true
}

// SetMicrophoneEnabled opens or closes the capture device.
func (c *Collector) SetMicrophoneEnabled(enabled bool) error {
	if c.mic == nil {
		return errors.New("microphone capture runs in the user session")
	}
	var err error
	if enabled {
		err = c.mic.Start()
	} else {
		c.mic.Stop()
	}
	if err != nil {
		c.logger.Warn("microphone monitor failed", "error", err)
	}
	return err
}

// Run samples until ctx is cancelled.
func (c *Collector) Run(ctx context.Context, interval time.Duration) {
	c.Refresh()
	if c.localSession {
		go c.watchApps(ctx)
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.Refresh()
		}
	}
}

// Refresh samples now and replaces the snapshot.
func (c *Collector) Refresh() {
	c.sampleMu.Lock()
	next := c.sample()
	c.sampleMu.Unlock()

	c.mu.Lock()
	prev := c.current
	hadPrevious := c.initialized
	c.current = next
	c.initialized = true
	c.mu.Unlock()

	if hadPrevious {
		c.emitTransitions(prev, next)
	}
}

// RefreshSlow forces the expensive platform probes (battery, volume, audio
// outputs) on the next refresh. Used after volume, mute and audio output
// commands.
func (c *Collector) RefreshSlow() {
	c.forceSlow.Store(true)
	c.forceAudio.Store(true)
	c.Refresh()
}

// Snapshot returns the latest sample.
func (c *Collector) Snapshot() state.State {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.current
}

func (c *Collector) sample() state.State {
	now := time.Now().UTC()
	out := state.State{UpdatedAt: now}

	if values, err := cpu.Percent(0, false); err == nil && len(values) > 0 {
		var total float64
		for _, value := range values {
			total += value
		}
		out.CPUPercent = round(total/float64(len(values)), 1)
	}

	if vm, err := mem.VirtualMemory(); err == nil {
		out.MemoryPercent = round(vm.UsedPercent, 1)
		out.MemoryUsedBytes = vm.Used
		out.MemoryTotalBytes = vm.Total
	}

	if uptime, err := host.Uptime(); err == nil {
		out.UptimeSeconds = uptime
	}

	if usage, err := disk.Usage(rootPath()); err == nil {
		out.Disks = []state.Disk{{
			Mount:       usage.Path,
			TotalBytes:  usage.Total,
			UsedBytes:   usage.Used,
			FreeBytes:   usage.Free,
			UsedPercent: round(usage.UsedPercent, 1),
		}}
	}

	if counters, err := gnet.IOCounters(false); err == nil && len(counters) > 0 {
		current := counters[0]
		out.Network.RxTotalBytes = current.BytesRecv
		out.Network.TxTotalBytes = current.BytesSent
		if c.prevNet != nil {
			seconds := now.Sub(c.prevNetAt).Seconds()
			if seconds > 0 {
				out.Network.RxBytesPerSecond = rate(current.BytesRecv, c.prevNet.BytesRecv, seconds)
				out.Network.TxBytesPerSecond = rate(current.BytesSent, c.prevNet.BytesSent, seconds)
			}
		}
		c.prevNet = &current
		c.prevNetAt = now
	}

	if c.networkAt.IsZero() || now.Sub(c.networkAt) >= 10*time.Second {
		if info, ok := platform.GetNetworkInfo(); ok {
			c.networkInfo = *info
			c.networkOK = true
		} else {
			c.networkOK = false
		}
		c.networkAt = now
	}
	if c.networkOK {
		out.Network.Type = c.networkInfo.Type
		out.Network.Interface = c.networkInfo.Interface
		out.Network.SSID = c.networkInfo.SSID
		out.Network.Gateway = c.networkInfo.Gateway
		out.Network.VPN = c.networkInfo.VPN
	}

	if c.forceSlow.Swap(false) || c.slowAt.IsZero() || now.Sub(c.slowAt) >= slowSampleInterval {
		if batt, ok := platform.Battery(); ok {
			batt.Percent = round(batt.Percent, 1)
			c.battery = batt
		} else {
			c.battery = nil
		}
		if volume, ok := platform.Volume(); ok && c.localSession {
			c.volume = volume
		} else {
			c.volume = nil
		}
		c.slowAt = now
	}
	out.Battery = c.battery
	out.Volume = c.volume

	if c.wolAt.IsZero() || now.Sub(c.wolAt) >= slowSampleInterval {
		if info, ok := platform.WakeOnLANInfo(); ok {
			c.wol = info
		} else {
			c.wol = nil
		}
		c.wolAt = now
	}
	out.WakeOnLAN = c.wol

	if c.localSession {
		if c.forceAudio.Swap(false) || c.audioAt.IsZero() || now.Sub(c.audioAt) >= audioSampleInterval {
			outputs := make([]state.AudioOutput, 0, 4)
			if list, ok := platform.AudioOutputs(); ok {
				for _, device := range list {
					outputs = append(outputs, state.AudioOutput{
						ID:         device.ID,
						Name:       device.Name,
						Transport:  device.Transport,
						Headphones: device.Headphones,
						Default:    device.Default,
					})
				}
			} else if device, ok := platform.AudioOutput(); ok {
				outputs = append(outputs, state.AudioOutput{
					ID:         device.ID,
					Name:       device.Name,
					Transport:  device.Transport,
					Headphones: device.Headphones,
					Default:    true,
				})
			}
			c.audioOutputs = outputs
			c.audioAt = now
		}
		if len(c.audioOutputs) > 0 {
			out.AudioOutputs = append([]state.AudioOutput(nil), c.audioOutputs...)
			for index := range out.AudioOutputs {
				if out.AudioOutputs[index].Default {
					selected := out.AudioOutputs[index]
					out.AudioOutput = &selected
					break
				}
			}
			if out.AudioOutput == nil {
				selected := out.AudioOutputs[0]
				out.AudioOutput = &selected
			}
		}
		if media, ok := platform.MediaSnapshot(); ok {
			out.Media = media
		}
	}

	if c.localSession && c.windowApp.Load() {
		window, ok := platform.ActiveWindow(c.windowTitle.Load())
		if ok {
			out.ActiveApp = window.AppName
			out.ActiveAppID = window.AppID
			accessibility := window.AccessibilityGranted
			out.AccessibilityGranted = &accessibility
			if c.windowTitle.Load() {
				out.ActiveWindowTitle = window.Title
				fullscreen := window.Fullscreen
				out.Fullscreen = &fullscreen
			}
		}
	}
	if !c.localSession {
		if out.UpdatedAt.IsZero() {
			out.UpdatedAt = now
		}
		return out
	}
	if inUse, ok := platform.MicrophoneInUse(); ok {
		out.MicrophoneInUse = &inUse
	}

	if c.mic != nil {
		if level, dbfs, ok := c.mic.Levels(); ok {
			out.Microphone = &state.Microphone{
				LevelPercent: round(level, 1),
				DBFS:         round(dbfs, 1),
			}
		}
	}

	if idle, ok := platform.IdleSeconds(); ok {
		out.Presence = &state.Presence{
			IdleSeconds: round(idle, 0),
			Present:     idle < presenceIdleSeconds,
		}
	}

	if locked, ok := platform.Locked(); ok {
		out.Locked = &locked
	}
	if displayOn, ok := platform.DisplayOn(); ok {
		out.DisplayOn = &displayOn
	}

	if out.UpdatedAt.IsZero() {
		out.UpdatedAt = now
	}
	return out
}

func (c *Collector) emitTransitions(prev, next state.State) {
	if c.bus == nil {
		return
	}
	if prev.Locked != nil && next.Locked != nil && *prev.Locked != *next.Locked {
		if *next.Locked {
			c.bus.Publish("locked", nil)
		} else {
			c.bus.Publish("unlocked", nil)
		}
	}
	if prev.DisplayOn != nil && next.DisplayOn != nil && *prev.DisplayOn != *next.DisplayOn {
		if *next.DisplayOn {
			c.bus.Publish("display_on", nil)
		} else {
			c.bus.Publish("display_off", nil)
		}
	}
	if prev.ActiveAppID != "" && next.ActiveAppID != "" && prev.ActiveAppID != next.ActiveAppID {
		c.bus.Publish("app_activated", map[string]any{
			"app_id":   next.ActiveAppID,
			"app_name": next.ActiveApp,
		})
	}
	if prev.AudioOutput != nil && next.AudioOutput != nil {
		switch {
		case prev.AudioOutput.Headphones != next.AudioOutput.Headphones:
			eventType := "headphones_disconnected"
			if next.AudioOutput.Headphones {
				eventType = "headphones_connected"
			}
			c.bus.Publish(eventType, map[string]any{
				"name":      next.AudioOutput.Name,
				"transport": next.AudioOutput.Transport,
			})
		case prev.AudioOutput.Name != next.AudioOutput.Name:
			c.bus.Publish("audio_output_changed", map[string]any{
				"name":      next.AudioOutput.Name,
				"transport": next.AudioOutput.Transport,
			})
		}
	}
}

func rate(current, previous uint64, seconds float64) float64 {
	if current < previous {
		return 0
	}
	return round(float64(current-previous)/seconds, 0)
}

func round(value float64, digits int) float64 {
	scale := math.Pow(10, float64(digits))
	return math.Round(value*scale) / scale
}

func rootPath() string {
	if runtime.GOOS == "windows" {
		drive := strings.TrimSpace(os.Getenv("SystemDrive"))
		if drive == "" {
			drive = "C:"
		}
		return drive + `\`
	}
	if runtime.GOOS == "darwin" {
		// The root volume is read-only and tiny; the data volume is the one
		// users care about.
		if info, err := os.Stat("/System/Volumes/Data"); err == nil && info.IsDir() {
			return "/System/Volumes/Data"
		}
	}
	return "/"
}
