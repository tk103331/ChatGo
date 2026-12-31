//go:build darwin

package computeruse

import (
	"math"
	"testing"
)

func TestDarwinNativeBindingsLoad(t *testing.T) {
	if err := loadNativeInput(); err != nil {
		t.Fatalf("loadNativeInput failed: %v", err)
	}
	if err := loadTapSymbols(); err != nil {
		t.Fatalf("loadTapSymbols failed: %v", err)
	}
	x, y, err := nativeCursor()
	if err != nil {
		t.Fatalf("nativeCursor failed: %v", err)
	}
	t.Logf("cursor=(%.1f, %.1f)", x, y)

	ds := nativeDisplays()
	if len(ds) == 0 {
		t.Log("no displays reported (headless environment)")
	} else {
		for _, d := range ds {
			t.Logf("display id=%d main=%v rect=(%.0f,%.0f %.0fx%.0f)", d.ID, d.Main, d.X, d.Y, d.W, d.H)
			if d.W <= 0 || d.H <= 0 {
				t.Fatalf("invalid display bounds: %+v", d)
			}
		}
	}

	// Verify purego ABI round-trip for mouse/scroll/keyboard event creation
	// without posting events to the live desktop.
	ev := cgEventCreateMouseEvent(cgSource, cgEventMouseMoved, cgPoint{X: 123.5, Y: 456.25}, 0)
	if ev == 0 {
		t.Fatal("CGEventCreateMouseEvent returned null")
	}
	cgEventSetIntegerValueField(ev, cgEventSourceUserData, kOurs)
	gotPt := cgEventGetLocation(ev)
	gotTag := cgEventGetIntegerValueField(ev, cgEventSourceUserData)
	cfReleaseInput(ev)
	if math.Abs(gotPt.X-123.5) > 0.5 || math.Abs(gotPt.Y-456.25) > 0.5 {
		t.Fatalf("CGPoint ABI mismatch: got (%.2f, %.2f), want (123.5, 456.25)", gotPt.X, gotPt.Y)
	}
	if gotTag != kOurs {
		t.Fatalf("kCGEventSourceUserData mismatch: got 0x%x, want 0x%x", gotTag, kOurs)
	}

	sev := cgEventCreateScrollWheelEvent2(cgSource, cgScrollEventUnitPixel, 2, -120, 40, 0)
	if sev == 0 {
		t.Fatal("CGEventCreateScrollWheelEvent2 returned null")
	}
	cfReleaseInput(sev)

	kev := cgEventCreateKeyboardEvent(cgSource, 36, true)
	if kev == 0 {
		t.Fatal("CGEventCreateKeyboardEvent returned null")
	}
	u16 := []uint16{'中'}
	cgEventKeyboardSetUnicodeString(kev, 1, &u16[0])
	safeCFRelease(kev)
}

func TestDarwinTISMainThreadSafetyAndTakeoverLifecycle(t *testing.T) {
	// Background goroutine with nil onMain must skip TIS calls safely instead
	// of invoking Carbon HIToolbox APIs off the main thread.
	done := make(chan struct{})
	go func() {
		defer close(done)
		called := false
		withPlainKeyboard(nil, func() { called = true })
		if !called {
			t.Error("withPlainKeyboard did not run body")
		}
		_ = nativeCmdQ(nil, 12)
	}()
	<-done

	// Repeated start/stop of the takeover monitor must never panic or race.
	tr := &TakeoverTracker{}
	for range 3 {
		if startNativeTakeoverMonitor(tr) {
			stopNativeTakeoverMonitor()
		}
	}
}
