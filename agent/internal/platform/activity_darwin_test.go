package platform

import (
	"os"
	"testing"
)

func TestActivity(t *testing.T) {
	if os.Getenv("ACTIVITY_TEST") != "1" {
		t.Skip("set ACTIVITY_TEST=1 to query the live session")
	}
	window, ok := ActiveWindow(true)
	t.Logf("window ok=%v app=%q id=%q title=%q fullscreen=%v ax=%v", ok, window.AppName, window.AppID, window.Title, window.Fullscreen, window.AccessibilityGranted)
	mic, micOK := MicrophoneInUse()
	t.Logf("microphone in use=%v ok=%v", mic, micOK)
	audio, audioOK := AudioOutput()
	t.Logf("audio ok=%v %+v", audioOK, audio)
	batt, battOK := Battery()
	t.Logf("battery ok=%v %+v", battOK, batt)
	network, networkOK := GetNetworkInfo()
	t.Logf("network ok=%v %+v", networkOK, network)
}
