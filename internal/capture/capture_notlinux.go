//go:build !darwin && !linux && !windows

package capture

func platformCapture() Capture { return clipboardCapture{} }

// SecureInputEnabled is only meaningful on macOS.
func SecureInputEnabled() bool { return false }
