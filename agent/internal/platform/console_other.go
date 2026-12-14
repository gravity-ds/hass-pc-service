//go:build !windows

package platform

// HideOwnConsole is a no-op outside Windows.
func HideOwnConsole() {}
