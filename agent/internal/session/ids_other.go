//go:build !windows

package session

// currentSessionID is only meaningful on Windows; other platforms run the
// agent as a single standalone process.
func currentSessionID() int { return 1 }
