package collect

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/shirou/gopsutil/v4/process"
	"howett.net/plist"
)

// runningAppBundles lists GUI application bundles. It is deliberately limited
// to application directories to avoid a flood of daemon events.
func (c *Collector) runningAppBundles() map[string]appBundle {
	bundles := map[string]appBundle{}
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
