//go:build !windows

// Stub so the package builds on non-Windows (the app itself is Windows-only).
package fps

// Counter is a no-op outside Windows.
type Counter struct{}

// New returns an idle counter.
func New() *Counter { return &Counter{} }

// Start does nothing off Windows.
func (c *Counter) Start() error { return nil }

// Stop does nothing off Windows.
func (c *Counter) Stop() {}

// FPS never reports a frame rate off Windows.
func (c *Counter) FPS(pids map[uint32]bool) (float64, bool) { return 0, false }
