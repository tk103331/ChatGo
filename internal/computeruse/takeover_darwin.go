//go:build darwin

package computeruse

import (
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	cgSessionEventTap            = 1
	cgTailAppendEventTap         = 1
	cgEventTapOptionListenOnly   = 1
	cgEventTapDisabledByTimeout  = 0xFFFFFFFE
	cgEventTapDisabledByUserIn   = 0xFFFFFFFF
)

var (
	tapLoadOnce sync.Once
	tapLoadErr  error

	cgEventTapCreate              func(tap, place, options uint32, eventsOfInterest uint64, callback uintptr, userInfo uintptr) uintptr
	cgEventTapEnable              func(tap uintptr, enable bool)
	cgEventGetIntegerValueField   func(event uintptr, field uint32) int64
	cgEventGetDoubleValueField    func(event uintptr, field uint32) float64
	cfMachPortCreateRunLoopSource func(alloc, port uintptr, order int64) uintptr
	cfMachPortInvalidate          func(port uintptr)
	cfRunLoopGetCurrent           func() uintptr
	cfRunLoopAddSource            func(rl, src, mode uintptr)
	cfRunLoopRun                  func()
	cfRunLoopStop                 func(rl uintptr)
	cfRetain                      func(cf uintptr) uintptr
	kCFRunLoopCommonModes         uintptr
)

func loadTapSymbols() error {
	tapLoadOnce.Do(func() {
		if err := loadNativeInput(); err != nil {
			tapLoadErr = err
			return
		}
		cg, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_GLOBAL|purego.RTLD_NOW)
		if err != nil {
			tapLoadErr = err
			return
		}
		cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_GLOBAL|purego.RTLD_NOW)
		if err != nil {
			tapLoadErr = err
			return
		}
		reg := func(fptr any, lib uintptr, name string) {
			if tapLoadErr != nil {
				return
			}
			sym, err := purego.Dlsym(lib, name)
			if err != nil {
				tapLoadErr = err
				return
			}
			purego.RegisterFunc(fptr, sym)
		}
		reg(&cgEventTapCreate, cg, "CGEventTapCreate")
		reg(&cgEventTapEnable, cg, "CGEventTapEnable")
		reg(&cgEventGetIntegerValueField, cg, "CGEventGetIntegerValueField")
		reg(&cgEventGetDoubleValueField, cg, "CGEventGetDoubleValueField")
		reg(&cfMachPortCreateRunLoopSource, cf, "CFMachPortCreateRunLoopSource")
		reg(&cfMachPortInvalidate, cf, "CFMachPortInvalidate")
		reg(&cfRunLoopGetCurrent, cf, "CFRunLoopGetCurrent")
		reg(&cfRunLoopAddSource, cf, "CFRunLoopAddSource")
		reg(&cfRunLoopRun, cf, "CFRunLoopRun")
		reg(&cfRunLoopStop, cf, "CFRunLoopStop")
		reg(&cfRetain, cf, "CFRetain")
		if p, err := purego.Dlsym(cf, "kCFRunLoopCommonModes"); err == nil && p != 0 {
			kCFRunLoopCommonModes = **(**uintptr)(unsafe.Pointer(&p))
		}
	})
	return tapLoadErr
}

// Active tap singleton state for the C callback.
var (
	tapMu          sync.Mutex
	activeTap      uintptr
	activeTapLoop  uintptr
	activeTapStop  *atomic.Bool
	activeTapDone  chan struct{}
	activeTracker  atomic.Pointer[TakeoverTracker]
	tapJitterMu    sync.Mutex
	tapJitterSince time.Time
	tapJitterDist  float64
	tapCallbackPtr uintptr
	tapCallbackOnce sync.Once
)

func getTapCallback() uintptr {
	tapCallbackOnce.Do(func() {
		tapCallbackPtr = purego.NewCallback(func(proxy, typ, event, userInfo uintptr) (ret uintptr) {
			ret = event
			defer func() {
				_ = recover()
			}()
			evType := uint32(typ)
			if evType == cgEventTapDisabledByTimeout || evType == cgEventTapDisabledByUserIn {
				tapMu.Lock()
				port := activeTap
				tapMu.Unlock()
				if port != 0 {
					cgEventTapEnable(port, true)
				}
				return event
			}
			if event == 0 {
				return event
			}
			if cgEventGetIntegerValueField(event, cgEventSourceUserData) == kOurs {
				return event
			}
			tr := activeTracker.Load()
			if tr == nil {
				return event
			}
			switch evType {
			case cgEventMouseMoved, cgEventLeftMouseDragged, cgEventRightMouseDragged, cgEventOtherMouseDragged:
				dx := math.Abs(cgEventGetDoubleValueField(event, cgMouseEventDeltaX))
				dy := math.Abs(cgEventGetDoubleValueField(event, cgMouseEventDeltaY))
				now := time.Now()
				tapJitterMu.Lock()
				if now.Sub(tapJitterSince) > 150*time.Millisecond {
					tapJitterSince = now
					tapJitterDist = 0
				}
				tapJitterDist += dx + dy
				dist := tapJitterDist
				tapJitterMu.Unlock()
				if dist < 4 {
					return event
				}
				if evType == cgEventMouseMoved {
					tr.Record(UserMoved, 0)
				} else {
					tr.Record(UserClicked, 0)
				}
			case cgEventScrollWheel:
				tr.Record(UserScrolled, 0)
			case cgEventKeyDown:
				code := uint16(cgEventGetIntegerValueField(event, cgKeyboardEventKeycode))
				tr.Record(UserTyped, code)
			case cgEventLeftMouseUp, cgEventRightMouseUp, cgEventOtherMouseUp:
				tr.Record(UserLetGo, 0)
			case cgEventLeftMouseDown, cgEventRightMouseDown, cgEventOtherMouseDown:
				tr.Record(UserClicked, 0)
			}
			return event
		})
	})
	return tapCallbackPtr
}

// startNativeTakeoverMonitor installs a listen-only CGEventTap that reports
// real user input to tracker while ignoring ChatGo's own kOurs events.
func startNativeTakeoverMonitor(tracker *TakeoverTracker) bool {
	if tracker == nil || loadTapSymbols() != nil || kCFRunLoopCommonModes == 0 {
		return false
	}
	tapMu.Lock()
	defer tapMu.Unlock()
	activeTracker.Store(tracker)
	if activeTap != 0 {
		return true
	}
	mask := uint64(1<<cgEventMouseMoved) |
		uint64(1<<cgEventLeftMouseDragged) |
		uint64(1<<cgEventRightMouseDragged) |
		uint64(1<<cgEventOtherMouseDragged) |
		uint64(1<<cgEventScrollWheel) |
		uint64(1<<cgEventKeyDown) |
		uint64(1<<cgEventLeftMouseDown) |
		uint64(1<<cgEventRightMouseDown) |
		uint64(1<<cgEventOtherMouseDown) |
		uint64(1<<cgEventLeftMouseUp) |
		uint64(1<<cgEventRightMouseUp) |
		uint64(1<<cgEventOtherMouseUp)

	port := cgEventTapCreate(cgSessionEventTap, cgTailAppendEventTap, cgEventTapOptionListenOnly, mask, getTapCallback(), 0)
	if port == 0 {
		return false
	}
	stopFlag := &atomic.Bool{}
	ready := make(chan uintptr, 1)
	done := make(chan struct{})
	// Retain one extra reference to port for stopNativeTakeoverMonitor's
	// CGEventTapEnable(port, false) call; the runloop goroutine owns the
	// original reference and invalidates/releases it on exit.
	callerPort := cfRetain(port)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(done)
		defer func() {
			_ = recover()
		}()
		src := cfMachPortCreateRunLoopSource(0, port, 0)
		if src == 0 {
			cfMachPortInvalidate(port)
			safeCFRelease(port)
			ready <- 0
			return
		}
		curRL := cfRunLoopGetCurrent()
		if curRL == 0 {
			safeCFRelease(src)
			cfMachPortInvalidate(port)
			safeCFRelease(port)
			ready <- 0
			return
		}
		rl := cfRetain(curRL)
		callerRL := cfRetain(curRL)
		cfRunLoopAddSource(rl, src, kCFRunLoopCommonModes)
		safeCFRelease(src)
		ready <- callerRL
		if !stopFlag.Load() {
			cfRunLoopRun()
		}
		cfMachPortInvalidate(port)
		safeCFRelease(port)
		safeCFRelease(rl)
	}()
	rl := <-ready
	if rl == 0 {
		safeCFRelease(callerPort)
		return false
	}
	activeTap = callerPort
	activeTapLoop = rl
	activeTapStop = stopFlag
	activeTapDone = done
	return true
}

func stopNativeTakeoverMonitor() {
	tapMu.Lock()
	port := activeTap
	rl := activeTapLoop
	stopFlag := activeTapStop
	done := activeTapDone
	activeTap = 0
	activeTapLoop = 0
	activeTapStop = nil
	activeTapDone = nil
	activeTracker.Store(nil)
	tapMu.Unlock()

	if stopFlag != nil {
		stopFlag.Store(true)
	}
	if port != 0 {
		cgEventTapEnable(port, false)
	}
	if rl != 0 {
		cfRunLoopStop(rl)
		safeCFRelease(rl)
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(time.Second):
		}
	}
	if port != 0 {
		safeCFRelease(port)
	}
}
