package collect

import (
	"context"
	"time"
)

// appBundle identifies one running GUI application.
type appBundle struct {
	ID   string
	Name string
}

// watchApps emits app_started/app_closed by watching GUI applications. The
// platform files decide which processes count as user-facing applications.
func (c *Collector) watchApps(ctx context.Context) {
	if c.bus == nil {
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
