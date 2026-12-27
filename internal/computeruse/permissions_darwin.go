//go:build darwin

package computeruse

import (
	"sync"

	"github.com/ebitengine/purego"
)

var (
	cgOnce              sync.Once
	preflightScreenFunc func() bool
	requestScreenFunc   func() bool
)

func initCoreGraphics() {
	cgOnce.Do(func() {
		lib, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_LAZY)
		if err != nil {
			return
		}
		if p, err := purego.Dlsym(lib, "CGPreflightScreenCaptureAccess"); err == nil && p != 0 {
			purego.RegisterFunc(&preflightScreenFunc, p)
		}
		if p, err := purego.Dlsym(lib, "CGRequestScreenCaptureAccess"); err == nil && p != 0 {
			purego.RegisterFunc(&requestScreenFunc, p)
		}
	})
}

// ScreenRecordingPermission reports "granted", "denied" or "unsupported".
func ScreenRecordingPermission() string {
	initCoreGraphics()
	if preflightScreenFunc == nil {
		return "unsupported"
	}
	if preflightScreenFunc() {
		return "granted"
	}
	return "denied"
}

// RequestScreenRecordingPermission asks macOS to show the screen-recording
// permission prompt (the app is added to System Settings).
func RequestScreenRecordingPermission() {
	initCoreGraphics()
	if requestScreenFunc != nil {
		requestScreenFunc()
	}
}
