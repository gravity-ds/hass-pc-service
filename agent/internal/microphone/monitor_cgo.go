//go:build cgo

// Package microphone captures the default input device and exposes a smoothed
// RMS level. It is intentionally opt-in because it keeps the microphone open.
package microphone

import (
	"encoding/binary"
	"errors"
	"math"
	"sync"
	"sync/atomic"

	"github.com/gen2brain/malgo"
)

const (
	sampleRate = 16000
	floorDBFS  = -60.0
)

// Monitor holds one capture device.
type Monitor struct {
	mu      sync.Mutex
	ctx     *malgo.AllocatedContext
	device  *malgo.Device
	running atomic.Bool
	level   atomic.Uint32 // float32 bits, 0..100
	dbfs    atomic.Uint32 // float32 bits, floorDBFS..0
	lastErr atomic.Value  // string
}

func New() *Monitor { return &Monitor{} }

func Supported() bool { return true }

// Start opens the default capture device if it is not already running.
func (m *Monitor) Start() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.device != nil {
		return nil
	}

	ctx, err := malgo.InitContext(nil, malgo.ContextConfig{}, nil)
	if err != nil {
		return m.fail(err)
	}

	infos, err := ctx.Devices(malgo.Capture)
	if err != nil {
		ctx.Free()
		return m.fail(err)
	}
	if len(infos) == 0 {
		ctx.Free()
		return m.fail(errors.New("no microphone found"))
	}

	config := malgo.DefaultDeviceConfig(malgo.Capture)
	config.Capture.Format = malgo.FormatS16
	config.Capture.Channels = 1
	config.SampleRate = sampleRate
	config.PeriodSizeInMilliseconds = 100

	selected := infos[0]
	for _, info := range infos {
		if info.IsDefault != 0 {
			selected = info
			break
		}
	}
	deviceID := selected.ID
	config.Capture.DeviceID = deviceID.Pointer()

	device, err := malgo.InitDevice(ctx.Context, config, malgo.DeviceCallbacks{Data: m.onData})
	if err != nil {
		ctx.Free()
		return m.fail(err)
	}
	if err := device.Start(); err != nil {
		device.Uninit()
		ctx.Free()
		return m.fail(err)
	}

	m.ctx = ctx
	m.device = device
	m.lastErr.Store("")
	m.running.Store(true)
	return nil
}

// Stop closes the capture device.
func (m *Monitor) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.running.Store(false)
	if m.device != nil {
		_ = m.device.Stop()
		m.device.Uninit()
		m.device = nil
	}
	if m.ctx != nil {
		m.ctx.Free()
		m.ctx = nil
	}
}

func (m *Monitor) Running() bool { return m.running.Load() }

// Levels returns the smoothed level percent and dBFS.
func (m *Monitor) Levels() (float64, float64, bool) {
	if !m.running.Load() {
		return 0, 0, false
	}
	level := math.Float32frombits(m.level.Load())
	dbfs := math.Float32frombits(m.dbfs.Load())
	return float64(level), float64(dbfs), true
}

func (m *Monitor) Error() string {
	if value, ok := m.lastErr.Load().(string); ok {
		return value
	}
	return ""
}

func (m *Monitor) fail(err error) error {
	m.lastErr.Store(err.Error())
	m.running.Store(false)
	return err
}

func (m *Monitor) onData(_, input []byte, _ uint32) {
	if len(input) < 2 {
		return
	}
	var sum float64
	samples := 0
	for i := 0; i+1 < len(input); i += 2 {
		value := int16(binary.LittleEndian.Uint16(input[i : i+2]))
		normalized := float64(value) / 32768.0
		sum += normalized * normalized
		samples++
	}
	if samples == 0 {
		return
	}
	rms := math.Sqrt(sum / float64(samples))
	dbfs := 20 * math.Log10(rms+1e-9)
	if dbfs < floorDBFS {
		dbfs = floorDBFS
	}
	if dbfs > 0 {
		dbfs = 0
	}
	level := (dbfs - floorDBFS) / -floorDBFS * 100
	if level < 0 {
		level = 0
	}
	if level > 100 {
		level = 100
	}

	previousLevel := math.Float32frombits(m.level.Load())
	previousDBFS := math.Float32frombits(m.dbfs.Load())
	if level > float64(previousLevel) {
		// Fast attack.
		level = level*0.6 + float64(previousLevel)*0.4
		dbfs = dbfs*0.6 + float64(previousDBFS)*0.4
	} else {
		// Slow release.
		level = level*0.15 + float64(previousLevel)*0.85
		dbfs = dbfs*0.15 + float64(previousDBFS)*0.85
	}

	m.level.Store(math.Float32bits(float32(level)))
	m.dbfs.Store(math.Float32bits(float32(dbfs)))
}
