//go:build windows && !cgo

// Package microphone captures the default input device and exposes a smoothed
// RMS level. The Windows build uses WASAPI directly so it keeps working with
// CGO disabled, which is how release binaries are built.
package microphone

import (
	"encoding/binary"
	"errors"
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/go-ole/go-ole"
	"github.com/moutend/go-wca/pkg/wca"
)

const (
	floorDBFS      = -60.0
	pollInterval   = 100 * time.Millisecond
	bufferDuration = 5000000 // REFERENCE_TIME units (100 ns), 500 ms.
	waveFormatIEEE = 3
	waveFormatExt  = 0xFFFE
)

var ksSubtypeFloat = [16]byte{0x03, 0x00, 0x00, 0x00, 0x00, 0x00, 0x10, 0x00, 0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}

// Monitor holds one WASAPI capture stream.
type Monitor struct {
	mu      sync.Mutex
	stop    chan struct{}
	done    chan struct{}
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
	if m.stop != nil {
		return nil
	}

	stop := make(chan struct{})
	done := make(chan struct{})
	ready := make(chan error, 1)
	m.stop = stop
	m.done = done
	go m.capture(stop, done, ready)

	if err := <-ready; err != nil {
		m.stop, m.done = nil, nil
		close(stop)
		<-done
		return m.fail(err)
	}
	m.lastErr.Store("")
	m.running.Store(true)
	return nil
}

// Stop closes the capture stream.
func (m *Monitor) Stop() {
	m.mu.Lock()
	stop, done := m.stop, m.done
	m.stop, m.done = nil, nil
	m.mu.Unlock()
	if stop == nil {
		return
	}
	close(stop)
	<-done
	m.running.Store(false)
}

func (m *Monitor) Running() bool { return m.running.Load() }

// Levels returns the smoothed level percent and dBFS.
func (m *Monitor) Levels() (float64, float64, bool) {
	if !m.running.Load() {
		return 0, 0, false
	}
	return float64(math.Float32frombits(m.level.Load())), float64(math.Float32frombits(m.dbfs.Load())), true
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

func (m *Monitor) capture(stop <-chan struct{}, done chan<- struct{}, ready chan<- error) {
	defer close(done)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if err := ole.CoInitializeEx(0, ole.COINIT_MULTITHREADED); err != nil {
		ready <- err
		return
	}
	defer ole.CoUninitialize()

	client, capture, format, err := openCapture()
	if err != nil {
		ready <- err
		return
	}
	if err := client.Start(); err != nil {
		capture.Release()
		client.Release()
		ready <- err
		return
	}
	ready <- nil

	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			_ = client.Stop()
			capture.Release()
			client.Release()
			return
		case <-ticker.C:
			m.drain(capture, format)
		}
	}
}

func openCapture() (*wca.IAudioClient, *wca.IAudioCaptureClient, audioFormat, error) {
	var format audioFormat
	var enumerator *wca.IMMDeviceEnumerator
	if err := wca.CoCreateInstance(wca.CLSID_MMDeviceEnumerator, 0, wca.CLSCTX_INPROC_SERVER, wca.IID_IMMDeviceEnumerator, &enumerator); err != nil {
		return nil, nil, format, err
	}
	defer enumerator.Release()

	var device *wca.IMMDevice
	if err := enumerator.GetDefaultAudioEndpoint(wca.ECapture, wca.DEVICE_STATE_ACTIVE, &device); err != nil {
		return nil, nil, format, errors.New("no default microphone: " + err.Error())
	}
	defer device.Release()

	var client *wca.IAudioClient
	if err := device.Activate(wca.IID_IAudioClient, wca.CLSCTX_INPROC_SERVER, nil, &client); err != nil {
		return nil, nil, format, err
	}

	var mixFormat *wca.WAVEFORMATEX
	if err := client.GetMixFormat(&mixFormat); err != nil || mixFormat == nil {
		client.Release()
		return nil, nil, format, errors.New("could not read the microphone format")
	}
	format = parseAudioFormat(mixFormat)

	if err := client.Initialize(wca.AUDCLNT_SHAREMODE_SHARED, 0, wca.REFERENCE_TIME(bufferDuration), 0, mixFormat, nil); err != nil {
		client.Release()
		return nil, nil, format, err
	}

	var capture *wca.IAudioCaptureClient
	if err := client.GetService(wca.IID_IAudioCaptureClient, &capture); err != nil {
		client.Release()
		return nil, nil, format, err
	}
	return client, capture, format, nil
}

type audioFormat struct {
	channels int
	bits     int
	float    bool
}

func (f audioFormat) bytesPerSample() int { return f.bits / 8 }

func parseAudioFormat(format *wca.WAVEFORMATEX) audioFormat {
	out := audioFormat{channels: int(format.NChannels), bits: int(format.WBitsPerSample)}
	switch format.WFormatTag {
	case waveFormatIEEE:
		out.float = true
	case waveFormatExt:
		// WAVEFORMATEXTENSIBLE appends wValidBitsPerSample (2) and
		// dwChannelMask (4) after WAVEFORMATEX, so SubFormat lives at +24.
		if format.CbSize >= 22 {
			subtype := *(*[16]byte)(unsafe.Add(unsafe.Pointer(format), 24))
			out.float = subtype == ksSubtypeFloat
		}
	}
	if out.channels <= 0 {
		out.channels = 1
	}
	if out.bits == 0 {
		out.bits = 16
	}
	return out
}

func (m *Monitor) drain(capture *wca.IAudioCaptureClient, format audioFormat) {
	for {
		var frames uint32
		if err := capture.GetNextPacketSize(&frames); err != nil || frames == 0 {
			return
		}
		var data *byte
		var read uint32
		var flags uint32
		var devicePosition, qpcPosition uint64
		if err := capture.GetBuffer(&data, &read, &flags, &devicePosition, &qpcPosition); err != nil {
			return
		}
		if read > 0 {
			if flags&wca.AUDCLNT_BUFFERFLAGS_SILENT != 0 || data == nil {
				m.consume(nil, format)
			} else {
				samples := unsafe.Slice(data, int(read)*format.channels*format.bytesPerSample())
				m.consume(samples, format)
			}
		}
		if err := capture.ReleaseBuffer(read); err != nil {
			return
		}
	}
}

// consume updates the smoothed level from one packet of interleaved samples.
func (m *Monitor) consume(samples []byte, format audioFormat) {
	var sum float64
	count := 0
	switch {
	case samples == nil:
		// Silence: no samples, the release smoothing pulls the level down.
	case format.float && format.bits == 32:
		for index := 0; index+4 <= len(samples); index += 4 {
			value := math.Float32frombits(binary.LittleEndian.Uint32(samples[index:]))
			normalized := float64(value)
			sum += normalized * normalized
			count++
		}
	case format.bits == 16:
		for index := 0; index+2 <= len(samples); index += 2 {
			normalized := float64(int16(binary.LittleEndian.Uint16(samples[index:]))) / 32768.0
			sum += normalized * normalized
			count++
		}
	case format.bits == 32:
		for index := 0; index+4 <= len(samples); index += 4 {
			normalized := float64(int32(binary.LittleEndian.Uint32(samples[index:]))) / 2147483648.0
			sum += normalized * normalized
			count++
		}
	case format.bits == 24:
		for index := 0; index+3 <= len(samples); index += 3 {
			raw := int32(samples[index]) | int32(samples[index+1])<<8 | int32(samples[index+2])<<16
			if raw&0x800000 != 0 {
				raw |= ^0xFFFFFF
			}
			normalized := float64(raw) / 8388608.0
			sum += normalized * normalized
			count++
		}
	}

	rms := 0.0
	if count > 0 {
		rms = math.Sqrt(sum / float64(count))
	}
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

	previousLevel := float64(math.Float32frombits(m.level.Load()))
	previousDBFS := float64(math.Float32frombits(m.dbfs.Load()))
	if level > previousLevel {
		level = level*0.6 + previousLevel*0.4
		dbfs = dbfs*0.6 + previousDBFS*0.4
	} else {
		level = level*0.15 + previousLevel*0.85
		dbfs = dbfs*0.15 + previousDBFS*0.85
	}

	m.level.Store(math.Float32bits(float32(level)))
	m.dbfs.Store(math.Float32bits(float32(dbfs)))
}
