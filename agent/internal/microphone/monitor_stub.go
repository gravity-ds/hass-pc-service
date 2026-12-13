//go:build !cgo && !windows

package microphone

import "errors"

// Monitor is a no-op build when cgo is unavailable.
type Monitor struct{}

func New() *Monitor { return &Monitor{} }

func Supported() bool { return false }

func (m *Monitor) Start() error { return errors.New("microphone capture requires cgo") }

func (m *Monitor) Stop() {}

func (m *Monitor) Running() bool { return false }

func (m *Monitor) Levels() (float64, float64, bool) { return 0, 0, false }

func (m *Monitor) Error() string { return "" }
