//go:build cgo

package microphone

import (
	"os"
	"testing"
	"time"
)

// TestDevice is opt-in because it opens the real microphone.
func TestDevice(t *testing.T) {
	if os.Getenv("MIC_TEST") != "1" {
		t.Skip("set MIC_TEST=1 to open the default microphone")
	}
	monitor := New()
	if err := monitor.Start(); err != nil {
		t.Fatalf("start: %v", err)
	}
	defer monitor.Stop()
	time.Sleep(2 * time.Second)
	level, dbfs, ok := monitor.Levels()
	t.Logf("level=%.1f%% dbfs=%.1f ok=%v error=%q", level, dbfs, ok, monitor.Error())
	if !ok {
		t.Fatal("monitor did not report a level")
	}
}
