package platform

/*
#cgo LDFLAGS: -framework Foundation -framework CoreFoundation
#include <stdlib.h>
#include <stdbool.h>

int pc_media_available(void);
int pc_media_snapshot(char **title, char **artist, char **album, double *position, double *duration, int *playing, int *pid, unsigned char **artwork, int *artwork_len);
int pc_media_command(int command);
*/
import "C"

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/gravity-ds/hass-pc-service/agent/internal/state"
)

type artworkEntry struct {
	hash string
	mime string
	data []byte
}

var darwinArtwork struct {
	sync.Mutex
	entries map[string]artworkEntry
}

// MediaSupported reports whether this platform can report and control media.
func MediaSupported() bool { return true }

// MediaSnapshot reads the current Now Playing session from MediaRemote.
func MediaSnapshot() (*state.Media, bool) {
	var title, artist, album *C.char
	var position, duration C.double
	var playing, pid C.int
	var artwork *C.uchar
	var artworkLen C.int

	ok := C.pc_media_snapshot(
		&title, &artist, &album,
		&position, &duration,
		&playing, &pid,
		&artwork, &artworkLen,
	)
	titleText := takeCString(title)
	artistText := takeCString(artist)
	albumText := takeCString(album)
	var artworkBytes []byte
	if artwork != nil && artworkLen > 0 {
		artworkBytes = C.GoBytes(unsafe.Pointer(artwork), artworkLen)
	}
	if artwork != nil {
		C.free(unsafe.Pointer(artwork))
	}
	if ok == 0 {
		return nil, false
	}

	hash := ""
	if len(artworkBytes) > 0 {
		sum := sha1.Sum(artworkBytes)
		hash = hex.EncodeToString(sum[:])
		storeDarwinArtwork(hash, artworkBytes)
	}

	app := ""
	if pid > 0 {
		app = mediaProcessName(int(pid))
	}
	stateName := "paused"
	if playing != 0 {
		stateName = "playing"
	}
	canSeek := app == "Apple Music" || app == "Spotify"
	return &state.Media{
		State:       stateName,
		App:         app,
		Title:       titleText,
		Artist:      artistText,
		Album:       albumText,
		PositionSec: int(position + 0.5),
		DurationSec: int(duration + 0.5),
		CanPlay:     true,
		CanPause:    true,
		CanSeek:     canSeek,
		CanNext:     true,
		CanPrev:     true,
		ArtworkHash: hash,
	}, true
}

// MediaArtwork returns cover art bytes for a hash reported in the state.
func MediaArtwork(hash string) ([]byte, string, error) {
	hash = strings.TrimSpace(hash)
	darwinArtwork.Lock()
	defer darwinArtwork.Unlock()
	entry, ok := darwinArtwork.entries[hash]
	if !ok || len(entry.data) == 0 {
		return nil, "", errors.New("artwork not available")
	}
	return entry.data, entry.mime, nil
}

func storeDarwinArtwork(hash string, data []byte) {
	mime := "image/jpeg"
	if len(data) >= 8 && data[0] == 0x89 && data[1] == 'P' && data[2] == 'N' && data[3] == 'G' {
		mime = "image/png"
	}
	darwinArtwork.Lock()
	defer darwinArtwork.Unlock()
	if darwinArtwork.entries == nil {
		darwinArtwork.entries = map[string]artworkEntry{}
	}
	if len(darwinArtwork.entries) >= 6 {
		darwinArtwork.entries = map[string]artworkEntry{}
	}
	darwinArtwork.entries[hash] = artworkEntry{hash: hash, mime: mime, data: data}
}

func mediaProcessName(pid int) string {
	out, err := exec.Command("ps", "-p", strconv.Itoa(pid), "-o", "comm=").Output()
	if err != nil {
		return ""
	}
	base := filepath.Base(strings.TrimSpace(string(out)))
	switch strings.ToLower(base) {
	case "music":
		return "Apple Music"
	case "spotify":
		return "Spotify"
	default:
		return base
	}
}

func mediaCommand(action string, params map[string]any) error {
	switch action {
	case "media_play_preset":
		return errors.New("media presets are resolved by the host")
	case "media_play_content":
		content, _ := stringParam(params, "content")
		app, _ := stringParam(params, "app")
		return darwinOpenMediaContent(content, app)
	case "media_seek":
		position, ok := floatParam(params, "position")
		if !ok || position < 0 {
			return errors.New("media_seek: missing or invalid position")
		}
		return darwinSeek(position)
	}
	command := -1
	name := ""
	switch action {
	case "media_play":
		command, name = 0, "play"
	case "media_pause":
		command, name = 1, "pause"
	case "media_stop":
		command, name = 3, "stop"
	case "media_next":
		command, name = 4, "next"
	case "media_previous":
		command, name = 5, "previous"
	default:
		return fmt.Errorf("unsupported action %q", action)
	}
	if C.pc_media_available() != 0 && C.pc_media_command(C.int(command)) != 0 {
		return nil
	}
	return darwinAppleScriptTransport(name, 0)
}

func darwinCurrentApp() string {
	if snapshot, ok := MediaSnapshot(); ok {
		return snapshot.App
	}
	return ""
}

func darwinSeek(position float64) error {
	app := darwinCurrentApp()
	if app != "Apple Music" && app != "Spotify" {
		return errors.New("seeking is not supported by the active player")
	}
	return darwinAppleScriptTransport("seek", position)
}

func darwinAppleScriptTransport(command string, position float64) error {
	app := darwinCurrentApp()
	// Fall back to checking whether one of the scriptable players is running.
	if app != "Apple Music" && app != "Spotify" {
		if darwinAppRunning("Spotify") {
			app = "Spotify"
		} else if darwinAppRunning("Music") {
			app = "Apple Music"
		}
	}
	application := ""
	switch app {
	case "Apple Music":
		application = "Music"
	case "Spotify":
		application = "Spotify"
	default:
		return errors.New("no active media session")
	}
	var statement string
	switch command {
	case "play":
		statement = "play"
	case "pause":
		statement = "pause"
	case "stop":
		statement = "pause"
	case "next":
		statement = "next track"
	case "previous":
		statement = "previous track"
	case "seek":
		statement = fmt.Sprintf("set player position to %.2f", position)
	default:
		return fmt.Errorf("unsupported media command %q", command)
	}
	script := fmt.Sprintf(`tell application "%s" to %s`, application, statement)
	return runAppleScript(script)
}

func darwinAppRunning(name string) bool {
	script := fmt.Sprintf(`application "%s" is running`, appleScriptEscape(name))
	out, err := runAppleScriptOutput(script)
	if err != nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(out), "true")
}

func darwinOpenMediaContent(content, app string) error {
	content = strings.TrimSpace(content)
	if content == "" || strings.ContainsAny(content, "\r\n") {
		return errors.New("empty or invalid media content")
	}
	normalizedApp := strings.ToLower(strings.TrimSpace(app))
	if normalizedApp == "music" || normalizedApp == "apple music" {
		if name, ok := strings.CutPrefix(content, "playlist:"); ok {
			return runAppleScript(fmt.Sprintf(`tell application "Music" to play playlist "%s"`, appleScriptEscape(strings.TrimSpace(name))))
		}
		if name, ok := strings.CutPrefix(content, "track:"); ok {
			return runAppleScript(fmt.Sprintf(`tell application "Music" to play (first track of library playlist 1 whose name contains "%s")`, appleScriptEscape(strings.TrimSpace(name))))
		}
		if info, err := os.Stat(content); err == nil && !info.IsDir() {
			return exec.Command("open", "-a", "Music", content).Run()
		}
	}
	if normalizedApp == "spotify" {
		if name, ok := strings.CutPrefix(content, "playlist:"); ok {
			content = "spotify:playlist:" + strings.TrimSpace(name)
		} else if name, ok := strings.CutPrefix(content, "track:"); ok {
			content = "spotify:track:" + strings.TrimSpace(name)
		}
	}
	return exec.Command("open", content).Run()
}

func runAppleScript(script string) error {
	_, err := runAppleScriptOutput(script)
	return err
}

func runAppleScriptOutput(script string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "osascript", "-e", script).CombinedOutput()
	if ctx.Err() == context.DeadlineExceeded {
		return "", errors.New("osascript timed out")
	}
	if err != nil {
		text := strings.TrimSpace(string(out))
		if text == "" {
			return "", fmt.Errorf("osascript: %w", err)
		}
		return "", fmt.Errorf("osascript: %w: %s", err, text)
	}
	return string(out), nil
}

func appleScriptEscape(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `"`, `\"`)
	return value
}
