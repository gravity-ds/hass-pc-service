package platform

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/gravity-ds/hass-pc-service/agent/internal/state"
)

// Windows media transport is driven through SMTC (System Media Transport
// Controls). Go has no first-party WinRT projection, so one hidden PowerShell
// process owns the WinRT objects and answers line-delimited JSON requests.
// This keeps the release build free of cgo and works on stock Windows 10/11.

type mediaWorkerRequest struct {
	ID       int     `json:"id"`
	Cmd      string  `json:"cmd"`
	Action   string  `json:"action,omitempty"`
	Position float64 `json:"position,omitempty"`
	Hash     string  `json:"hash,omitempty"`
}

type mediaWorkerSnapshot struct {
	State       string  `json:"state"`
	App         string  `json:"app"`
	Title       string  `json:"title"`
	Artist      string  `json:"artist"`
	Album       string  `json:"album"`
	Position    float64 `json:"position"`
	Duration    float64 `json:"duration"`
	CanPlay     bool    `json:"can_play"`
	CanPause    bool    `json:"can_pause"`
	CanSeek     bool    `json:"can_seek"`
	CanNext     bool    `json:"can_next"`
	CanPrev     bool    `json:"can_prev"`
	ArtworkHash string  `json:"artwork_hash"`
	ArtworkMime string  `json:"artwork_mime"`
}

type mediaWorkerResponse struct {
	ID    int                  `json:"id"`
	OK    bool                 `json:"ok"`
	Error string               `json:"error"`
	Media *mediaWorkerSnapshot `json:"media"`
	Data  string               `json:"data"`
	Mime  string               `json:"mime"`
}

type mediaWorkerProcess struct {
	mu      sync.Mutex
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	scanner *bufio.Scanner
	nextID  int
}

var mediaWorker mediaWorkerProcess

func ensureMediaWorkerLocked() error {
	if mediaWorker.cmd != nil {
		return nil
	}
	script := strings.ReplaceAll(mediaPowerShellScript, "__BT__", "`")
	script = strings.ReplaceAll(script, "__CR__", "\r")
	encoded := base64.StdEncoding.EncodeToString(utf16LEBytes(script))
	command := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-EncodedCommand", encoded)
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	stdin, err := command.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := command.StdoutPipe()
	if err != nil {
		return err
	}
	command.Stderr = io.Discard
	if err := command.Start(); err != nil {
		return err
	}
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64*1024), 8*1024*1024)
	mediaWorker.cmd = command
	mediaWorker.stdin = stdin
	mediaWorker.scanner = scanner
	mediaWorker.nextID = 0
	return nil
}

func stopMediaWorkerLocked() {
	if mediaWorker.cmd != nil && mediaWorker.cmd.Process != nil {
		_ = mediaWorker.cmd.Process.Kill()
		_ = mediaWorker.cmd.Wait()
	}
	mediaWorker.cmd = nil
	mediaWorker.stdin = nil
	mediaWorker.scanner = nil
}

func mediaWorkerCall(request mediaWorkerRequest) (*mediaWorkerResponse, error) {
	mediaWorker.mu.Lock()
	defer mediaWorker.mu.Unlock()
	if err := ensureMediaWorkerLocked(); err != nil {
		return nil, err
	}
	mediaWorker.nextID++
	request.ID = mediaWorker.nextID
	payload, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	if _, err := mediaWorker.stdin.Write(append(payload, '\n')); err != nil {
		stopMediaWorkerLocked()
		return nil, err
	}

	scanner := mediaWorker.scanner
	type readResult struct {
		line string
		err  error
	}
	done := make(chan readResult, 1)
	go func() {
		if scanner.Scan() {
			done <- readResult{line: scanner.Text()}
			return
		}
		err := scanner.Err()
		if err == nil {
			err = errors.New("media worker closed the connection")
		}
		done <- readResult{err: err}
	}()

	select {
	case result := <-done:
		if result.err != nil {
			stopMediaWorkerLocked()
			return nil, result.err
		}
		var response mediaWorkerResponse
		if err := json.Unmarshal([]byte(result.line), &response); err != nil {
			stopMediaWorkerLocked()
			return nil, fmt.Errorf("media worker returned invalid JSON: %w", err)
		}
		if response.ID != request.ID {
			stopMediaWorkerLocked()
			return nil, errors.New("media worker response id mismatch")
		}
		return &response, nil
	case <-time.After(5 * time.Second):
		stopMediaWorkerLocked()
		return nil, errors.New("media worker timed out")
	}
}

// MediaSupported reports whether this platform can report and control media.
func MediaSupported() bool { return true }

// MediaSnapshot returns the current media session, if any.
func MediaSnapshot() (*state.Media, bool) {
	response, err := mediaWorkerCall(mediaWorkerRequest{Cmd: "state"})
	if err != nil || response == nil || !response.OK || response.Media == nil {
		return nil, false
	}
	snapshot := response.Media
	if snapshot.State == "" {
		return nil, false
	}
	out := &state.Media{
		State:       snapshot.State,
		App:         friendlyMediaApp(snapshot.App),
		Title:       strings.TrimSpace(snapshot.Title),
		Artist:      strings.TrimSpace(snapshot.Artist),
		Album:       strings.TrimSpace(snapshot.Album),
		PositionSec: int(math.Round(snapshot.Position)),
		DurationSec: int(math.Round(snapshot.Duration)),
		CanPlay:     snapshot.CanPlay,
		CanPause:    snapshot.CanPause,
		CanSeek:     snapshot.CanSeek,
		CanNext:     snapshot.CanNext,
		CanPrev:     snapshot.CanPrev,
		ArtworkHash: snapshot.ArtworkHash,
	}
	return out, true
}

// MediaArtwork returns cached cover art bytes for a hash reported in the state.
func MediaArtwork(hash string) ([]byte, string, error) {
	hash = strings.TrimSpace(hash)
	if hash == "" {
		return nil, "", errors.New("no artwork hash")
	}
	response, err := mediaWorkerCall(mediaWorkerRequest{Cmd: "artwork", Hash: hash})
	if err != nil {
		return nil, "", err
	}
	if response == nil || !response.OK || response.Data == "" {
		message := "artwork not available"
		if response != nil && response.Error != "" {
			message = response.Error
		}
		return nil, "", errors.New(message)
	}
	data, err := base64.StdEncoding.DecodeString(response.Data)
	if err != nil {
		return nil, "", err
	}
	mime := response.Mime
	if mime == "" {
		mime = "image/jpeg"
	}
	return data, mime, nil
}

func mediaCommand(action string, params map[string]any) error {
	switch action {
	case "media_play_preset":
		return errors.New("media presets are resolved by the host")
	case "media_play_content":
		content, _ := stringParam(params, "content")
		return openMediaContent(content)
	case "media_seek":
		position, ok := floatParam(params, "position")
		if !ok || position < 0 {
			return errors.New("media_seek: missing or invalid position")
		}
		return mediaTransport("seek", position)
	}
	command := ""
	switch action {
	case "media_play":
		command = "play"
	case "media_pause":
		command = "pause"
	case "media_stop":
		command = "stop"
	case "media_next":
		command = "next"
	case "media_previous":
		command = "previous"
	default:
		return fmt.Errorf("unsupported action %q", action)
	}
	return mediaTransport(command, 0)
}

func mediaTransport(command string, position float64) error {
	response, err := mediaWorkerCall(mediaWorkerRequest{Cmd: "command", Action: command, Position: position})
	if err != nil {
		return err
	}
	if response == nil || !response.OK {
		message := "media command failed"
		if response != nil && response.Error != "" {
			message = response.Error
		}
		return errors.New(message)
	}
	return nil
}

// openMediaContent hands a URL, app URI or file path to the Windows shell.
// It never goes through cmd.exe, so URL metacharacters cannot inject commands.
func openMediaContent(content string) error {
	content = strings.TrimSpace(content)
	if content == "" {
		return errors.New("empty media content")
	}
	verb, _ := syscall.UTF16PtrFromString("open")
	target, err := syscall.UTF16PtrFromString(content)
	if err != nil {
		return err
	}
	shell32 := syscall.NewLazyDLL("shell32.dll")
	shellExecute := shell32.NewProc("ShellExecuteW")
	result, _, _ := shellExecute.Call(
		0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(target)),
		0,
		0,
		1, // SW_SHOWNORMAL
	)
	if result <= 32 {
		return fmt.Errorf("could not open %q", content)
	}
	return nil
}

// friendlyMediaApp turns an AUMID or executable name into a readable name.
func friendlyMediaApp(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	lower := strings.ToLower(trimmed)
	known := []struct {
		needle string
		name   string
	}{
		{"spotify", "Spotify"},
		{"applemusic", "Apple Music"},
		{"itunes", "Apple Music"},
		{"yandex", "Yandex Music"},
		{"яндекс", "Yandex Music"},
		{"chrome", "Google Chrome"},
		{"msedge", "Microsoft Edge"},
		{"firefox", "Mozilla Firefox"},
		{"vlc", "VLC"},
		{"foobar", "foobar2000"},
		{"aimp", "AIMP"},
		{"deezer", "Deezer"},
		{"tidal", "TIDAL"},
		{"musicbee", "MusicBee"},
	}
	for _, entry := range known {
		if strings.Contains(lower, entry.needle) {
			return entry.name
		}
	}
	if index := strings.LastIndex(trimmed, "!"); index >= 0 && index+1 < len(trimmed) {
		trimmed = trimmed[index+1:]
	}
	if index := strings.LastIndexAny(trimmed, `\/`); index >= 0 && index+1 < len(trimmed) {
		trimmed = trimmed[index+1:]
	}
	trimmed = strings.TrimSuffix(trimmed, ".exe")
	return trimmed
}

// mediaPowerShellScript is the long-lived SMTC worker. __BT__ stands for a
// PowerShell backtick, which keeps the Go raw string literal intact.
const mediaPowerShellScript = `
$ErrorActionPreference = 'Stop'
try { [Console]::OutputEncoding = [System.Text.Encoding]::UTF8 } catch {}
Add-Type -AssemblyName System.Runtime.WindowsRuntime
$asTaskGeneric = ([System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object { $_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation__BT__1' })[0]
function Await($op, $type) {
  $task = $asTaskGeneric.MakeGenericMethod($type).Invoke($null, @($op))
  $task.Wait(-1) | Out-Null
  return $task.Result
}
[Windows.Media.Control.GlobalSystemMediaTransportControlsSessionManager, Windows.Media.Control, ContentType=WindowsRuntime] | Out-Null
[Windows.Media.Control.GlobalSystemMediaTransportControlsSessionMediaProperties, Windows.Media.Control, ContentType=WindowsRuntime] | Out-Null

$script:manager = $null
function Get-Manager {
  if ($script:manager -eq $null) {
    $script:manager = Await ([Windows.Media.Control.GlobalSystemMediaTransportControlsSessionManager]::RequestAsync()) ([Windows.Media.Control.GlobalSystemMediaTransportControlsSessionManager])
  }
  return $script:manager
}

function Get-ActiveSession {
  try {
    $m = Get-Manager
    $sessions = $m.GetSessions()
    $fallback = $null
    foreach ($session in $sessions) {
      try {
        $info = $session.GetPlaybackInfo()
        if ([string]$info.PlaybackStatus -eq 'Playing') { return $session }
        if ($fallback -eq $null) { $fallback = $session }
      } catch {}
    }
    if ($fallback -ne $null) { return $fallback }
    return $m.GetCurrentSession()
  } catch { return $null }
}

function Get-SessionState($session) {
  try {
    if ($session -eq $null) { return $null }
    $info = $session.GetPlaybackInfo()
    $timeline = $session.GetTimelineProperties()
    $properties = Await ($session.TryGetMediaPropertiesAsync()) ([Windows.Media.Control.GlobalSystemMediaTransportControlsSessionMediaProperties])
    $status = [string]$info.PlaybackStatus
    $state = 'idle'
    switch ($status) {
      'Playing' { $state = 'playing' }
      'Paused' { $state = 'paused' }
      'Stopped' { $state = 'stopped' }
      'Opened' { $state = 'paused' }
      'Closed' { $state = 'stopped' }
      'Changing' { $state = 'playing' }
    }
    $duration = 0.0
    if ($timeline.EndTime.TotalSeconds -gt 0) { $duration = $timeline.EndTime.TotalSeconds }
    $controls = $info.Controls
    $result = [ordered]@{
      state = $state
      app = [string]$session.SourceAppUserModelId
      title = [string]$properties.Title
      artist = [string]$properties.Artist
      album = [string]$properties.AlbumTitle
      position = [math]::Round($timeline.Position.TotalSeconds, 2)
      duration = [math]::Round($duration, 2)
      can_play = [bool]$controls.IsPlayEnabled
      can_pause = [bool]$controls.IsPauseEnabled
      can_seek = [bool]$controls.IsPlaybackPositionEnabled
      can_next = [bool]$controls.IsNextEnabled
      can_prev = [bool]$controls.IsPreviousEnabled
      artwork_hash = ''
      artwork_mime = ''
    }
    return $result
  } catch { return $null }
}

function Invoke-MediaCommand($action, $position) {
  $session = Get-ActiveSession
  if ($session -eq $null) { throw 'no active media session' }
  switch ($action) {
    'play' { [void](Await ($session.TryPlayAsync()) ([bool])) }
    'pause' { [void](Await ($session.TryPauseAsync()) ([bool])) }
    'play_pause' { [void](Await ($session.TryTogglePlayPauseAsync()) ([bool])) }
    'stop' { [void](Await ($session.TryStopAsync()) ([bool])) }
    'next' { [void](Await ($session.TrySkipNextAsync()) ([bool])) }
    'previous' { [void](Await ($session.TrySkipPreviousAsync()) ([bool])) }
    'seek' {
      $ticks = [int64]($position * 10000000)
      [void](Await ($session.TryChangePlaybackPositionAsync($ticks)) ([bool]))
    }
    default { throw "unknown command $action" }
  }
}

while ($true) {
  $line = [Console]::In.ReadLine()
  if ($line -eq $null) { break }
  $response = [ordered]@{ id = 0; ok = $false }
  try {
    $request = $line | ConvertFrom-Json
    $response.id = [int]$request.id
    switch ([string]$request.cmd) {
      'state' {
        $session = Get-ActiveSession
        $response.media = Get-SessionState $session
        $response.ok = $true
      }
      'command' {
        Invoke-MediaCommand ([string]$request.action) ([double]$request.position)
        $response.ok = $true
      }
      'artwork' {
        $response.error = 'artwork not available'
      }
      default { $response.error = 'unknown command' }
    }
  } catch {
    $response.ok = $false
    $response.error = $_.Exception.Message
  }
  [Console]::Out.WriteLine(($response | ConvertTo-Json -Compress -Depth 5))
  [Console]::Out.Flush()
}
`
