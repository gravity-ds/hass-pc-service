// Package state defines the data model shared by the collector and the API.
package state

import "time"

// State is a point-in-time snapshot of the machine. All values are optional
// unless the corresponding capability is advertised by the agent.
type State struct {
	UpdatedAt time.Time `json:"updated_at"`

	CPUPercent       float64 `json:"cpu_percent"`
	MemoryPercent    float64 `json:"memory_percent"`
	MemoryUsedBytes  uint64  `json:"memory_used_bytes"`
	MemoryTotalBytes uint64  `json:"memory_total_bytes"`
	UptimeSeconds    uint64  `json:"uptime_seconds"`

	Disks   []Disk  `json:"disks"`
	Network Network `json:"network"`

	Battery    *Battery    `json:"battery,omitempty"`
	Presence   *Presence   `json:"presence,omitempty"`
	Volume     *Volume     `json:"volume,omitempty"`
	Microphone *Microphone `json:"microphone,omitempty"`
	Locked     *bool       `json:"locked,omitempty"`
	DisplayOn  *bool       `json:"display_on,omitempty"`
	Media      *Media      `json:"media,omitempty"`
	WakeOnLAN  *WakeOnLAN  `json:"wake_on_lan,omitempty"`

	ActiveApp            string        `json:"active_app,omitempty"`
	ActiveAppID          string        `json:"active_app_id,omitempty"`
	ActiveWindowTitle    string        `json:"active_window_title,omitempty"`
	Fullscreen           *bool         `json:"fullscreen,omitempty"`
	AccessibilityGranted *bool         `json:"accessibility_granted,omitempty"`
	MicrophoneInUse      *bool         `json:"microphone_in_use,omitempty"`
	AudioOutput          *AudioOutput  `json:"audio_output,omitempty"`
	AudioOutputs         []AudioOutput `json:"audio_outputs,omitempty"`
}

type Disk struct {
	Mount       string  `json:"mount"`
	TotalBytes  uint64  `json:"total_bytes"`
	UsedBytes   uint64  `json:"used_bytes"`
	FreeBytes   uint64  `json:"free_bytes"`
	UsedPercent float64 `json:"used_percent"`
}

type Network struct {
	RxBytesPerSecond float64 `json:"rx_bytes_per_second"`
	TxBytesPerSecond float64 `json:"tx_bytes_per_second"`
	RxTotalBytes     uint64  `json:"rx_total_bytes"`
	TxTotalBytes     uint64  `json:"tx_total_bytes"`

	Type      string `json:"type,omitempty"`
	Interface string `json:"interface,omitempty"`
	SSID      string `json:"ssid,omitempty"`
	Gateway   string `json:"gateway,omitempty"`
	VPN       bool   `json:"vpn,omitempty"`
}

type Battery struct {
	Percent float64 `json:"percent"`
	State   string  `json:"state"`
}

type Presence struct {
	IdleSeconds float64 `json:"idle_seconds"`
	Present     bool    `json:"present"`
}

type Volume struct {
	Level int  `json:"level"`
	Muted bool `json:"muted"`
}

type Microphone struct {
	LevelPercent float64 `json:"level_percent"`
	DBFS         float64 `json:"dbfs"`
}

type AudioOutput struct {
	ID         string `json:"id,omitempty"`
	Name       string `json:"name"`
	Transport  string `json:"transport"`
	Headphones bool   `json:"headphones"`
	Default    bool   `json:"default,omitempty"`
}

// AudioOutputs is a list of selectable output devices; the default one is
// marked with Default.
// (stored on State as AudioOutputs []AudioOutput)

type Media struct {
	State       string `json:"state"`
	Title       string `json:"title,omitempty"`
	Artist      string `json:"artist,omitempty"`
	Album       string `json:"album,omitempty"`
	App         string `json:"app,omitempty"`
	ArtworkURL  string `json:"artwork_url,omitempty"`
	ArtworkHash string `json:"artwork_hash,omitempty"`
	PositionSec int    `json:"position_sec,omitempty"`
	DurationSec int    `json:"duration_sec,omitempty"`
	CanPlay     bool   `json:"can_play,omitempty"`
	CanPause    bool   `json:"can_pause,omitempty"`
	CanSeek     bool   `json:"can_seek,omitempty"`
	CanNext     bool   `json:"can_next,omitempty"`
	CanPrev     bool   `json:"can_prev,omitempty"`
}

// WakeOnLAN describes how to wake this machine from another host.
type WakeOnLAN struct {
	Supported bool   `json:"supported"`
	Enabled   bool   `json:"enabled"`
	MAC       string `json:"mac,omitempty"`
	Interface string `json:"interface,omitempty"`
	Broadcast string `json:"broadcast,omitempty"`
}
