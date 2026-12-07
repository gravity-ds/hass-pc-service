//go:build !darwin && !windows

package collect

// runningAppBundles is empty on platforms without an app watcher yet.
func (c *Collector) runningAppBundles() map[string]appBundle {
	return map[string]appBundle{}
}
