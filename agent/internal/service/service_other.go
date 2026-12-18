//go:build !windows

// Package service installs and runs the background service on Windows.
package service

import (
	"context"
	"errors"
)

// Name is the Windows service name.
const Name = "PCAgent"

var errUnsupported = errors.New("service mode is only supported on Windows yet")

// Run reports that the Windows service wrapper is not implemented elsewhere.
func Run(run func(context.Context) error) error { return errUnsupported }

// Install is not available outside Windows.
func Install(string) error { return errUnsupported }

// Uninstall is not available outside Windows.
func Uninstall() error { return errUnsupported }

// InstallSession is not available outside Windows.
func InstallSession(string) error { return errUnsupported }

// UninstallSession is not available outside Windows.
func UninstallSession() error { return errUnsupported }

// SessionTaskRunning is always false outside Windows.
func SessionTaskRunning() bool { return false }

// ProtectFile is a no-op outside Windows.
func ProtectFile(string) error { return nil }

// IsElevated is meaningless outside Windows.
func IsElevated() bool { return true }

// EnsureMachineAutostart is not available outside Windows.
func EnsureMachineAutostart(string) error { return errUnsupported }

// RemoveMachineAutostart is not available outside Windows.
func RemoveMachineAutostart() error { return errUnsupported }

// StartSessionHelper is not available outside Windows.
func StartSessionHelper(string) error { return errUnsupported }

// EnsureFirewall is not available outside Windows.
func EnsureFirewall(string) error { return errUnsupported }

// RemoveFirewall is not available outside Windows.
func RemoveFirewall() error { return errUnsupported }

// Executable is not needed outside Windows.
func Executable() (string, error) { return "", errUnsupported }
