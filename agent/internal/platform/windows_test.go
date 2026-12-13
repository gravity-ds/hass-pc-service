//go:build windows

package platform

import (
	"testing"

	"golang.org/x/sys/windows/registry"
)

func TestConsentStoreDetectsActiveCapture(t *testing.T) {
	const root = `Software\PcAgentTest\ConsentStore\microphone`
	const app = `Software\PcAgentTest\ConsentStore\microphone\NonPackaged\TestApp`
	t.Cleanup(func() {
		_ = registry.DeleteKey(registry.CURRENT_USER, app)
		_ = registry.DeleteKey(registry.CURRENT_USER, root+`\NonPackaged`)
		_ = registry.DeleteKey(registry.CURRENT_USER, root)
		_ = registry.DeleteKey(registry.CURRENT_USER, `Software\PcAgentTest\ConsentStore`)
		_ = registry.DeleteKey(registry.CURRENT_USER, `Software\PcAgentTest`)
	})

	key, _, err := registry.CreateKey(registry.CURRENT_USER, app, registry.ALL_ACCESS)
	if err != nil {
		t.Fatalf("create key: %v", err)
	}
	defer key.Close()

	if err := key.SetQWordValue("LastUsedTimeStart", 200); err != nil {
		t.Fatalf("set start: %v", err)
	}
	if err := key.SetQWordValue("LastUsedTimeStop", 100); err != nil {
		t.Fatalf("set stop: %v", err)
	}
	if !consentStoreInUse(registry.CURRENT_USER, root) {
		t.Fatal("an active capture should be reported")
	}

	if err := key.SetQWordValue("LastUsedTimeStop", 300); err != nil {
		t.Fatalf("set stop: %v", err)
	}
	if consentStoreInUse(registry.CURRENT_USER, root) {
		t.Fatal("a finished capture should not be reported")
	}
}

func TestClassifyAudioOutput(t *testing.T) {
	cases := []struct {
		name       string
		formFactor uint32
		transport  string
		headphones bool
	}{
		{"Speakers (Realtek(R) Audio)", 1, "built-in", false},
		{"Headphones (Realtek(R) Audio)", 3, "built-in", true},
		{"LG ULTRAWIDE (NVIDIA High Definition Audio)", 9, "hdmi", false},
		{"WH-1000XM5 (Bluetooth)", 0, "bluetooth", true},
		{"USB Audio Device", 0, "usb", false},
		{"Headset Earphone (HyperX)", 5, "built-in", true},
		{"DisplayPort Output", 0, "displayport", false},
	}
	for _, testCase := range cases {
		transport, headphones := classifyAudioOutput(testCase.name, testCase.formFactor)
		if transport != testCase.transport || headphones != testCase.headphones {
			t.Errorf("%q: got %q/%v, want %q/%v", testCase.name, transport, headphones, testCase.transport, testCase.headphones)
		}
	}
}

func TestBetterAdapterPrefersGatewayThenMetric(t *testing.T) {
	ethernet := &adapterSummary{kind: "ethernet", gateway: "192.168.1.1", metric: 25}
	wifi := &adapterSummary{kind: "wifi", gateway: "192.168.1.1", metric: 35}
	if !betterAdapter(ethernet, wifi) {
		t.Error("lower metric should win")
	}

	withoutGateway := &adapterSummary{kind: "wifi", metric: 5}
	if betterAdapter(withoutGateway, ethernet) {
		t.Error("an adapter without a gateway should not win")
	}
	if !betterAdapter(ethernet, withoutGateway) {
		t.Error("an adapter with a gateway should win")
	}

	unknownMetric := &adapterSummary{kind: "ethernet", metric: 0}
	if betterAdapter(unknownMetric, ethernet) {
		t.Error("a zero metric should not win over a known one")
	}
}
