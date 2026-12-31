//go:build darwin

package computeruse

import (
	"context"
	"errors"
	"fmt"
	"math"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
	"unsafe"

	"github.com/ebitengine/purego"
)

// kOurs tags every CGEvent injected by ChatGo so the takeover CGEventTap can
// distinguish our synthetic actions from the user's real mouse/keyboard input.
const kOurs int64 = 0x534b5944 // 'SKYD'

// CoreGraphics event constants (from CGEventTypes.h & IOLLEvent.h).
const (
	cgEventSourceStateHIDSystemState = 1
	cgHIDEventTap                    = 0
	cgScrollEventUnitPixel           = 0

	cgEventLeftMouseDown     = 1
	cgEventLeftMouseUp       = 2
	cgEventRightMouseDown    = 3
	cgEventRightMouseUp      = 4
	cgEventMouseMoved        = 5
	cgEventLeftMouseDragged  = 6
	cgEventRightMouseDragged = 7
	cgEventKeyDown           = 10
	cgEventKeyUp             = 11
	cgEventFlagsChanged      = 12
	cgEventScrollWheel       = 22
	cgEventOtherMouseDown    = 25
	cgEventOtherMouseUp      = 26
	cgEventOtherMouseDragged = 27

	cgMouseEventClickState = 1
	cgMouseEventDeltaX     = 4
	cgMouseEventDeltaY     = 5
	cgKeyboardEventKeycode = 9
	cgEventSourceUserData  = 42

	cgEventFlagShift   uint64 = 1 << 17
	cgEventFlagControl uint64 = 1 << 18
	cgEventFlagOption  uint64 = 1 << 19
	cgEventFlagCmd     uint64 = 1 << 20
	cgEventFlagFn      uint64 = 1 << 23
	cgEventFlagNumPad  uint64 = 1 << 21

	cgFlagDevShift   uint64 = 0x2
	cgFlagDevControl uint64 = 0x1
	cgFlagDevOption  uint64 = 0x20
	cgFlagDevCmd     uint64 = 0x8

	kVKCapsLock    = 57
	kVKRightCmd    = 54
	kVKFunction    = 63
	kUCKeyActDown  = 0
	kUCNoDeadKeys  = 1
	carbonCmdKey   = 1 << 8
	carbonShiftKey = 1 << 9
)

type cgPoint struct{ X, Y float64 }
type cgSize struct{ W, H float64 }
type cgRect struct {
	Origin cgPoint
	Size   cgSize
}

var (
	nativeInputOnce sync.Once
	nativeInputErr  error

	cgSource uintptr

	cgEventSourceCreate                        func(stateID int32) uintptr
	cgEventSourceSetUserData                   func(source uintptr, userData int64)
	cgEventSourceSetLocalEventsSuppressionInt  func(source uintptr, seconds float64)
	cgEventSourceButtonState                   func(stateID int32, button uint32) bool
	cgEventSourceKeyState                      func(stateID int32, key uint16) bool
	cgEventCreate                              func(source uintptr) uintptr
	cgEventGetLocation                         func(event uintptr) cgPoint
	cgEventCreateMouseEvent                    func(source uintptr, mouseType uint32, pos cgPoint, button uint32) uintptr
	cgEventCreateScrollWheelEvent2             func(source uintptr, units uint32, wheelCount uint32, wheel1, wheel2, wheel3 int32) uintptr
	cgEventCreateKeyboardEvent                 func(source uintptr, virtualKey uint16, keyDown bool) uintptr
	cgEventSetType                             func(event uintptr, typ uint32)
	cgEventSetFlags                            func(event uintptr, flags uint64)
	cgEventGetFlags                            func(event uintptr) uint64
	cgEventSetIntegerValueField                func(event uintptr, field uint32, value int64)
	cgEventKeyboardSetUnicodeString            func(event uintptr, length uint64, unicodeString *uint16)
	cgEventPost                                func(tap uint32, event uintptr)
	cgGetActiveDisplayList                     func(maxDisplays uint32, activeDisplays *uint32, displayCount *uint32) int32
	cgGetOnlineDisplayList                     func(maxDisplays uint32, onlineDisplays *uint32, displayCount *uint32) int32
	cgMainDisplayID                            func() uint32
	cgDisplayBounds                            func(display uint32) cgRect
	cgDisplayIsMain                            func(display uint32) bool
	cfReleaseInput                             func(cf uintptr)
	cfEqualInput                               func(a, b uintptr) bool
	cfDataGetBytePtr                           func(data uintptr) uintptr
	pthreadMainNP                              func() int32

	// Carbon Text Input Sources (optional; used for plain-ASCII switching & layout lookup).
	tisCopyCurrentInputSource      func() uintptr
	tisCopyCurrentASCIICapable     func() uintptr
	tisCopyCurrentKeyboardLayout   func() uintptr
	tisGetInputSourceProperty      func(src, key uintptr) uintptr
	tisSelectInputSource           func(src uintptr) int32
	lmGetKbdType                   func() uint8
	ucKeyTranslate                 func(layout uintptr, keyCode uint16, keyAction uint16, modKeyState uint32, kbdType uint32, options uint32, deadKeyState *uint32, maxLen uint64, actualLen *uint64, unicodeStr *uint16) int32
	kTISPropInputSourceType        uintptr
	kTISTypeKeyboardLayout         uintptr
	kTISPropUnicodeKeyLayoutData   uintptr
)

func loadNativeInput() error {
	nativeInputOnce.Do(func() {
		const (
			cgPath     = "/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics"
			cfPath     = "/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation"
			carbonPath = "/System/Library/Frameworks/Carbon.framework/Carbon"
		)
		cg, err := purego.Dlopen(cgPath, purego.RTLD_GLOBAL|purego.RTLD_NOW)
		if err != nil {
			nativeInputErr = fmt.Errorf("dlopen CoreGraphics: %w", err)
			return
		}
		cf, err := purego.Dlopen(cfPath, purego.RTLD_GLOBAL|purego.RTLD_NOW)
		if err != nil {
			nativeInputErr = fmt.Errorf("dlopen CoreFoundation: %w", err)
			return
		}
		reg := func(fptr any, lib uintptr, name string) {
			if nativeInputErr != nil {
				return
			}
			sym, err := purego.Dlsym(lib, name)
			if err != nil {
				nativeInputErr = fmt.Errorf("dlsym %s: %w", name, err)
				return
			}
			purego.RegisterFunc(fptr, sym)
		}

		reg(&cgEventSourceCreate, cg, "CGEventSourceCreate")
		reg(&cgEventSourceSetUserData, cg, "CGEventSourceSetUserData")
		reg(&cgEventSourceSetLocalEventsSuppressionInt, cg, "CGEventSourceSetLocalEventsSuppressionInterval")
		reg(&cgEventSourceButtonState, cg, "CGEventSourceButtonState")
		reg(&cgEventSourceKeyState, cg, "CGEventSourceKeyState")
		reg(&cgEventCreate, cg, "CGEventCreate")
		reg(&cgEventGetLocation, cg, "CGEventGetLocation")
		reg(&cgEventCreateMouseEvent, cg, "CGEventCreateMouseEvent")
		reg(&cgEventCreateScrollWheelEvent2, cg, "CGEventCreateScrollWheelEvent2")
		reg(&cgEventCreateKeyboardEvent, cg, "CGEventCreateKeyboardEvent")
		reg(&cgEventSetType, cg, "CGEventSetType")
		reg(&cgEventSetFlags, cg, "CGEventSetFlags")
		reg(&cgEventGetFlags, cg, "CGEventGetFlags")
		reg(&cgEventSetIntegerValueField, cg, "CGEventSetIntegerValueField")
		reg(&cgEventKeyboardSetUnicodeString, cg, "CGEventKeyboardSetUnicodeString")
		reg(&cgEventPost, cg, "CGEventPost")
		reg(&cgGetActiveDisplayList, cg, "CGGetActiveDisplayList")
		reg(&cgGetOnlineDisplayList, cg, "CGGetOnlineDisplayList")
		reg(&cgMainDisplayID, cg, "CGMainDisplayID")
		reg(&cgDisplayBounds, cg, "CGDisplayBounds")
		reg(&cgDisplayIsMain, cg, "CGDisplayIsMain")
		reg(&cfReleaseInput, cf, "CFRelease")
		reg(&cfEqualInput, cf, "CFEqual")
		reg(&cfDataGetBytePtr, cf, "CFDataGetBytePtr")
		if sys, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_GLOBAL|purego.RTLD_NOW); err == nil {
			if sym, err := purego.Dlsym(sys, "pthread_main_np"); err == nil && sym != 0 {
				purego.RegisterFunc(&pthreadMainNP, sym)
			}
		}
		if nativeInputErr != nil {
			return
		}

		cgSource = cgEventSourceCreate(cgEventSourceStateHIDSystemState)
		if cgSource != 0 {
			cgEventSourceSetUserData(cgSource, kOurs)
			cgEventSourceSetLocalEventsSuppressionInt(cgSource, 0)
		}

		// Optional Carbon HIToolbox symbols for IME switching and Cmd+Q layout lookup.
		if carb, err := purego.Dlopen(carbonPath, purego.RTLD_GLOBAL|purego.RTLD_NOW); err == nil {
			optReg := func(fptr any, name string) {
				if sym, err := purego.Dlsym(carb, name); err == nil && sym != 0 {
					purego.RegisterFunc(fptr, sym)
				}
			}
			optReg(&tisCopyCurrentInputSource, "TISCopyCurrentKeyboardInputSource")
			optReg(&tisCopyCurrentASCIICapable, "TISCopyCurrentASCIICapableKeyboardLayoutInputSource")
			optReg(&tisCopyCurrentKeyboardLayout, "TISCopyCurrentKeyboardLayoutInputSource")
			optReg(&tisGetInputSourceProperty, "TISGetInputSourceProperty")
			optReg(&tisSelectInputSource, "TISSelectInputSource")
			optReg(&lmGetKbdType, "LMGetKbdType")
			optReg(&ucKeyTranslate, "UCKeyTranslate")
			if p, err := purego.Dlsym(carb, "kTISPropertyInputSourceType"); err == nil && p != 0 {
				kTISPropInputSourceType = **(**uintptr)(unsafe.Pointer(&p))
			}
			if p, err := purego.Dlsym(carb, "kTISTypeKeyboardLayout"); err == nil && p != 0 {
				kTISTypeKeyboardLayout = **(**uintptr)(unsafe.Pointer(&p))
			}
			if p, err := purego.Dlsym(carb, "kTISPropertyUnicodeKeyLayoutData"); err == nil && p != 0 {
				kTISPropUnicodeKeyLayoutData = **(**uintptr)(unsafe.Pointer(&p))
			}
		}
	})
	return nativeInputErr
}

func nativeInputAvailable() bool {
	return loadNativeInput() == nil
}

func cgFlagsOf(m Mod) uint64 {
	var f uint64
	if m&ModShift != 0 {
		f |= cgEventFlagShift | cgFlagDevShift
	}
	if m&ModControl != 0 {
		f |= cgEventFlagControl | cgFlagDevControl
	}
	if m&ModOption != 0 {
		f |= cgEventFlagOption | cgFlagDevOption
	}
	if m&ModCmd != 0 {
		f |= cgEventFlagCmd | cgFlagDevCmd
	}
	if m&ModFn != 0 {
		f |= cgEventFlagFn
	}
	return f
}

func safeCFRelease(cf uintptr) {
	if cf != 0 && cfReleaseInput != nil {
		cfReleaseInput(cf)
	}
}

func isMainThread() bool {
	return pthreadMainNP != nil && pthreadMainNP() != 0
}

// runOnMainForTIS runs fn on the macOS main thread, which Carbon HIToolbox
// TIS/LM APIs require to avoid libdispatch main-queue assertions. It returns
// false without running fn when called from a background thread with no
// main-thread dispatcher.
func runOnMainForTIS(onMain func(func()), fn func()) bool {
	if isMainThread() {
		fn()
		return true
	}
	if onMain == nil {
		return false
	}
	onMain(fn)
	return true
}

func postCGEvent(ev uintptr) {
	if ev == 0 {
		return
	}
	cgEventSetIntegerValueField(ev, cgEventSourceUserData, kOurs)
	cgEventPost(cgHIDEventTap, ev)
	safeCFRelease(ev)
}

func nativeDisplays() []Display {
	if loadNativeInput() != nil {
		return nil
	}
	var ids [16]uint32
	var count uint32
	if cgGetActiveDisplayList(uint32(len(ids)), &ids[0], &count) != 0 || count == 0 {
		count = 0
		if cgGetOnlineDisplayList(uint32(len(ids)), &ids[0], &count) != 0 || count == 0 {
			if mainID := cgMainDisplayID(); mainID != 0 {
				ids[0] = mainID
				count = 1
			}
		}
	}
	if count == 0 {
		return nil
	}
	out := make([]Display, 0, count)
	for i := uint32(0); i < count; i++ {
		b := cgDisplayBounds(ids[i])
		if b.Size.W <= 0 || b.Size.H <= 0 {
			continue
		}
		out = append(out, Display{
			Index: int(i) + 1,
			ID:    ids[i],
			Main:  cgDisplayIsMain(ids[i]),
			Rect:  Rect{X: b.Origin.X, Y: b.Origin.Y, W: b.Size.W, H: b.Size.H},
		})
	}
	return NormalizeDisplays(out)
}

func nativeCursor() (float64, float64, error) {
	if err := loadNativeInput(); err != nil {
		return 0, 0, err
	}
	ev := cgEventCreate(0)
	if ev == 0 {
		return 0, 0, errors.New("无法读取鼠标位置")
	}
	p := cgEventGetLocation(ev)
	safeCFRelease(ev)
	return p.X, p.Y, nil
}

func cgButtonNo(button string) (uint32, bool) {
	switch strings.ToLower(strings.TrimSpace(button)) {
	case "", "left", "primary":
		return 0, true
	case "right", "secondary":
		return 1, true
	case "middle", "center":
		return 2, true
	}
	return 0, false
}

func nativeMouseMove(x, y float64, heldButton string, mods Mod) error {
	if err := loadNativeInput(); err != nil {
		return err
	}
	cx, cy, _ := nativeCursor()
	typ := uint32(cgEventMouseMoved)
	btn := uint32(0)
	if heldButton != "" {
		b, ok := cgButtonNo(heldButton)
		if !ok {
			return fmt.Errorf("不支持的鼠标按键: %s", heldButton)
		}
		btn = b
		switch b {
		case 0:
			typ = cgEventLeftMouseDragged
		case 1:
			typ = cgEventRightMouseDragged
		default:
			typ = cgEventOtherMouseDragged
		}
	}
	ev := cgEventCreateMouseEvent(cgSource, typ, cgPoint{X: x, Y: y}, btn)
	if ev == 0 {
		return errors.New("创建鼠标移动事件失败")
	}
	cgEventSetIntegerValueField(ev, cgMouseEventDeltaX, int64(math.Round(x-cx)))
	cgEventSetIntegerValueField(ev, cgMouseEventDeltaY, int64(math.Round(y-cy)))
	cgEventSetFlags(ev, cgFlagsOf(mods))
	postCGEvent(ev)
	return nil
}

func nativeMouseButton(button string, down bool, x, y float64, clicks int, mods Mod) error {
	if err := loadNativeInput(); err != nil {
		return err
	}
	b, ok := cgButtonNo(button)
	if !ok {
		return fmt.Errorf("不支持的鼠标按键: %s", button)
	}
	var typ uint32
	switch {
	case b == 0 && down:
		typ = cgEventLeftMouseDown
	case b == 0 && !down:
		typ = cgEventLeftMouseUp
	case b == 1 && down:
		typ = cgEventRightMouseDown
	case b == 1 && !down:
		typ = cgEventRightMouseUp
	case down:
		typ = cgEventOtherMouseDown
	default:
		typ = cgEventOtherMouseUp
	}
	if clicks <= 0 {
		clicks = 1
	}
	ev := cgEventCreateMouseEvent(cgSource, typ, cgPoint{X: x, Y: y}, b)
	if ev == 0 {
		return errors.New("创建鼠标按键事件失败")
	}
	cgEventSetIntegerValueField(ev, cgMouseEventClickState, int64(clicks))
	cgEventSetFlags(ev, cgFlagsOf(mods))
	postCGEvent(ev)
	return nil
}

func nativeScroll(dx, dy float64, mods Mod) error {
	if err := loadNativeInput(); err != nil {
		return err
	}
	// On macOS CGEvent scroll wheel, positive wheel1 scrolls up; invert so
	// positive dy scrolls down as callers expect.
	wy := int32(math.Round(-dy))
	wx := int32(math.Round(-dx))
	ev := cgEventCreateScrollWheelEvent2(cgSource, cgScrollEventUnitPixel, 2, wy, wx, 0)
	if ev == 0 {
		return errors.New("创建滚轮事件失败")
	}
	cgEventSetFlags(ev, cgFlagsOf(mods))
	postCGEvent(ev)
	return nil
}

func nativeKey(k KeySpec, down bool, mods Mod) error {
	if err := loadNativeInput(); err != nil {
		return err
	}
	ev := cgEventCreateKeyboardEvent(cgSource, k.Code, down)
	if ev == 0 {
		return errors.New("创建键盘事件失败")
	}
	flags := cgFlagsOf(mods)
	if k.Mod != 0 {
		cgEventSetType(ev, cgEventFlagsChanged)
	} else {
		existing := cgEventGetFlags(ev)
		flags |= existing & (cgEventFlagNumPad | cgEventFlagFn)
	}
	cgEventSetFlags(ev, flags)
	postCGEvent(ev)
	return nil
}

var plainKbdMu sync.Mutex

// withPlainKeyboard temporarily switches out of an active IME (such as Pinyin)
// onto an ASCII-capable keyboard layout while injecting text so characters are
// not swallowed by composition. All Carbon TIS calls are dispatched onto the
// macOS main thread to avoid HIToolbox main-queue assertions.
func withPlainKeyboard(onMain func(func()), fn func()) {
	if loadNativeInput() != nil || tisCopyCurrentInputSource == nil || tisCopyCurrentASCIICapable == nil || tisSelectInputSource == nil || tisGetInputSourceProperty == nil || kTISPropInputSourceType == 0 || kTISTypeKeyboardLayout == 0 {
		fn()
		return
	}
	plainKbdMu.Lock()
	defer plainKbdMu.Unlock()
	var prev uintptr
	switched := false
	runOnMainForTIS(onMain, func() {
		if cur := tisCopyCurrentInputSource(); cur != 0 {
			typ := tisGetInputSourceProperty(cur, kTISPropInputSourceType)
			if typ == 0 || !cfEqualInput(typ, kTISTypeKeyboardLayout) {
				if plain := tisCopyCurrentASCIICapable(); plain != 0 {
					if tisSelectInputSource(plain) == 0 {
						prev = cur
						switched = true
					} else {
						safeCFRelease(cur)
					}
					safeCFRelease(plain)
				} else {
					safeCFRelease(cur)
				}
			} else {
				safeCFRelease(cur)
			}
		}
	})
	if switched {
		time.Sleep(50 * time.Millisecond)
	}
	defer func() {
		if prev != 0 {
			if !runOnMainForTIS(onMain, func() {
				tisSelectInputSource(prev)
				safeCFRelease(prev)
			}) {
				safeCFRelease(prev)
			}
		}
	}()
	fn()
}

func nativeTypeText(ctx context.Context, onMain func(func()), text string) error {
	if err := loadNativeInput(); err != nil {
		return err
	}
	var runErr error
	withPlainKeyboard(onMain, func() {
		for _, r := range text {
			if err := ctx.Err(); err != nil {
				runErr = err
				return
			}
			switch r {
			case '\r':
				continue
			case '\n':
				_ = nativeKey(KeySpec{Code: 36}, true, 0)
				time.Sleep(12 * time.Millisecond)
				_ = nativeKey(KeySpec{Code: 36}, false, 0)
				time.Sleep(10 * time.Millisecond)
				continue
			case '\t':
				_ = nativeKey(KeySpec{Code: 48}, true, 0)
				time.Sleep(12 * time.Millisecond)
				_ = nativeKey(KeySpec{Code: 48}, false, 0)
				time.Sleep(10 * time.Millisecond)
				continue
			}
			u16 := utf16.Encode([]rune{r})
			if len(u16) == 0 {
				continue
			}
			for _, down := range []bool{true, false} {
				ev := cgEventCreateKeyboardEvent(cgSource, 0, down)
				if ev == 0 {
					runErr = errors.New("创建文本输入事件失败")
					return
				}
				cgEventSetFlags(ev, 0)
				cgEventKeyboardSetUnicodeString(ev, uint64(len(u16)), &u16[0])
				runtime.KeepAlive(u16)
				postCGEvent(ev)
			}
			time.Sleep(8 * time.Millisecond)
		}
	})
	return runErr
}

// nativeLetGo releases every currently depressed mouse button and keyboard key
// in HID state to recover from stuck input after an interrupted sequence.
func nativeLetGo() error {
	if err := loadNativeInput(); err != nil {
		return err
	}
	x, y, _ := nativeCursor()
	for b := uint32(0); b < 3; b++ {
		if cgEventSourceButtonState(cgEventSourceStateHIDSystemState, b) {
			name := []string{"left", "right", "middle"}[b]
			_ = nativeMouseButton(name, false, x, y, 1, 0)
		}
	}
	for k := uint16(0); k < 128; k++ {
		if k == kVKCapsLock {
			continue
		}
		if cgEventSourceKeyState(cgEventSourceStateHIDSystemState, k) {
			isMod := k >= kVKRightCmd && k <= kVKFunction
			spec := KeySpec{Code: k}
			if isMod {
				spec.Mod = ModShift // flagsChanged event
			}
			_ = nativeKey(spec, false, 0)
		}
	}
	return nil
}

// nativeCmdQ reports whether virtual key code produces 'q'/'Q' while Cmd is
// held on the active keyboard layout (handles Dvorak - QWERTY Cmd, etc.).
// Carbon TIS/LM calls are executed on the macOS main thread when available.
func nativeCmdQ(onMain func(func()), code uint16) bool {
	if loadNativeInput() != nil || tisCopyCurrentKeyboardLayout == nil || tisGetInputSourceProperty == nil || ucKeyTranslate == nil || lmGetKbdType == nil || kTISPropUnicodeKeyLayoutData == 0 {
		return false
	}
	var matched bool
	runOnMainForTIS(onMain, func() {
		src := tisCopyCurrentKeyboardLayout()
		if src == 0 {
			return
		}
		defer safeCFRelease(src)
		data := tisGetInputSourceProperty(src, kTISPropUnicodeKeyLayoutData)
		if data == 0 {
			return
		}
		layoutPtr := cfDataGetBytePtr(data)
		if layoutPtr == 0 {
			return
		}
		kbdType := uint32(lmGetKbdType())
		for _, mods := range []uint32{carbonCmdKey >> 8, (carbonCmdKey | carbonShiftKey) >> 8} {
			var dead uint32
			var out [4]uint16
			var n uint64
			if ucKeyTranslate(layoutPtr, code, kUCKeyActDown, mods, kbdType, kUCNoDeadKeys, &dead, 4, &n, &out[0]) == 0 && n == 1 {
				if out[0] == 'q' || out[0] == 'Q' {
					matched = true
					return
				}
			}
		}
	})
	return matched
}
