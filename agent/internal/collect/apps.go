package collect

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v4/process"
	"howett.net/plist"
)

type appBundle struct {
	ID   string
	Name string
}

// watchApps emits app_started/app_closed by watching GUI app bundles. It is
// deliberately limited to macOS and to application directories to avoid a
// flood of daemon events.
func (c *Collector) watchApps(ctx context.Context) {
	if runtime.GOOS != "darwin" || c.bus == nil {
		return
	}
	seen := c.runningAppBundles()
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			current := c.runningAppBundles()
			if !c.windowApp.Load() {
				seen = current
				continue
			}
			for path, app := range current {
				if _, ok := seen[path]; !ok {
					c.bus.Publish("app_started", map[string]any{
						"app_id":   app.ID,
						"app_name": app.Name,
					})
				}
			}
			for path, app := range seen {
				if _, ok := current[path]; !ok {
					c.bus.Publish("app_closed", map[string]any{
						"app_id":   app.ID,
						"app_name": app.Name,
					})
				}
			}
			seen = current
		}
	}
}

func (c *Collector) runningAppBundles() map[string]appBundle {
	bundles := map[string]appBundle{}
	if runtime.GOOS != "darwin" {
		return bundles
	}
	processes, err := process.Processes()
	if err != nil {
		return bundles
	}
	for _, proc := range processes {
		exe, err := proc.Exe()
		if err != nil || exe == "" {
			continue
		}
		if !strings.Contains(exe, "/Applications/") && !strings.Contains(exe, "/System/Applications/") {
			continue
		}
		index := strings.Index(exe, ".app/")
		if index < 0 {
			continue
		}
		bundlePath := exe[:index+4]
		// Ignore helpers, XPC services, plug-ins and extensions inside the
		// bundle. Only the main executable lives under Contents/MacOS.
		if !strings.HasPrefix(exe[len(bundlePath):], "/Contents/MacOS/") {
			continue
		}
		name := strings.TrimSuffix(filepath.Base(bundlePath), ".app")
		if name == "" {
			continue
		}
		bundles[bundlePath] = appBundle{
			ID:   c.bundleID(bundlePath, name),
			Name: name,
		}
	}
	return bundles
}

func (c *Collector) bundleID(bundlePath, fallback string) string {
	c.bundleMu.Lock()
	defer c.bundleMu.Unlock()
	if cached, ok := c.bundleIDs[bundlePath]; ok {
		return cached
	}
	id := fallback
	data, err := os.ReadFile(filepath.Join(bundlePath, "Contents", "Info.plist"))
	if err == nil {
		var info struct {
			BundleID string `plist:"CFBundleIdentifier"`
		}
		if _, err := plist.Unmarshal(data, &info); err == nil && info.BundleID != "" {
			id = info.BundleID
		}
	}
	c.bundleIDs[bundlePath] = id
	return id
}
