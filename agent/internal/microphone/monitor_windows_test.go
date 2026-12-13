//go:build windows && !cgo

package microphone

import (
	"encoding/binary"
	"math"
	"testing"
	"unsafe"

	"github.com/moutend/go-wca/pkg/wca"
)

func TestParseAudioFormatFloatExtensible(t *testing.T) {
	buffer := make([]byte, 40)
	format := (*wca.WAVEFORMATEX)(unsafe.Pointer(&buffer[0]))
	format.WFormatTag = waveFormatExt
	format.NChannels = 2
	format.WBitsPerSample = 32
	format.CbSize = 22
	copy(buffer[24:40], ksSubtypeFloat[:])

	parsed := parseAudioFormat(format)
	if !parsed.float || parsed.bits != 32 || parsed.channels != 2 {
		t.Fatalf("unexpected format: %+v", parsed)
	}
}

func TestParseAudioFormatPCM16(t *testing.T) {
	buffer := make([]byte, 18)
	format := (*wca.WAVEFORMATEX)(unsafe.Pointer(&buffer[0]))
	format.WFormatTag = wca.WAVE_FORMAT_PCM
	format.NChannels = 1
	format.WBitsPerSample = 16

	parsed := parseAudioFormat(format)
	if parsed.float || parsed.bits != 16 || parsed.channels != 1 {
		t.Fatalf("unexpected format: %+v", parsed)
	}
}

func TestConsumeRaisesLevelForLoudFloatSamples(t *testing.T) {
	monitor := New()
	monitor.running.Store(true)
	format := audioFormat{channels: 1, bits: 32, float: true}

	samples := make([]byte, 4*480)
	for index := 0; index < len(samples); index += 4 {
		binary.LittleEndian.PutUint32(samples[index:], math.Float32bits(0.5))
	}
	for index := 0; index < 40; index++ {
		monitor.consume(samples, format)
	}

	level, dbfs, ok := monitor.Levels()
	if !ok {
		t.Fatal("levels unavailable")
	}
	if level < 85 || level > 95 {
		t.Errorf("level = %.1f, want about 90", level)
	}
	if dbfs > -4 || dbfs < -8 {
		t.Errorf("dbfs = %.1f, want about -6", dbfs)
	}
}

func TestConsumeDecaysTowardsSilence(t *testing.T) {
	monitor := New()
	monitor.running.Store(true)
	format := audioFormat{channels: 1, bits: 16}

	loud := make([]byte, 2*480)
	for index := 0; index < len(loud); index += 2 {
		binary.LittleEndian.PutUint16(loud[index:], uint16(16384))
	}
	for index := 0; index < 40; index++ {
		monitor.consume(loud, format)
	}
	before, _, _ := monitor.Levels()

	for index := 0; index < 40; index++ {
		monitor.consume(nil, format)
	}
	after, dbfs, _ := monitor.Levels()
	if after >= before {
		t.Errorf("level did not decay: before %.1f, after %.1f", before, after)
	}
	if dbfs > floorDBFS+1 {
		t.Errorf("dbfs = %.1f, want the floor", dbfs)
	}
}
