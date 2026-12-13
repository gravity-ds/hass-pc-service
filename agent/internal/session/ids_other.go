//go:build !windows

package session

import "time"

// currentSessionID is only meaningful on Windows; other platforms run the
// agent as a single standalone process.
func currentSessionID() int { return 1 }

// acquireInstanceMutex never blocks outside Windows.
func acquireInstanceMutex(time.Duration) (func(), bool) { return func() {}, true }
