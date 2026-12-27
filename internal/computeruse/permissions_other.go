//go:build !darwin

package computeruse

// ScreenRecordingPermission is only applicable to macOS.
func ScreenRecordingPermission() string { return "unsupported" }

// RequestScreenRecordingPermission is a no-op outside macOS.
func RequestScreenRecordingPermission() {}
