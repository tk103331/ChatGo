package computeruse

import (
	"errors"
	"sync"
	"time"
)

// Hands represents which input device(s) an action or user input involves.
type Hands uint8

const (
	OnMouse Hands = 1 << iota
	OnKeys
	OnBoth = OnMouse | OnKeys
)

// UserKind classifies real user input observed while automation is active.
type UserKind int

const (
	UserMoved UserKind = iota
	UserScrolled
	UserClicked // mouse button down / drag
	UserTyped
	UserLetGo // mouse button up
)

// ErrUserTakeover indicates the user actively moved the mouse or typed, so
// automated input yielded immediately.
var ErrUserTakeover = errors.New("检测到用户正在操作键鼠，桌面自动化已主动让权")

const (
	// keyedRest prevents automated clicks from stealing focus for 1.5s after
	// the user's last keystroke.
	keyedRest = 1500 * time.Millisecond
	// doubleEscWindow triggers an emergency stop when the user taps Esc twice
	// within this interval.
	doubleEscWindow = time.Second
	kVKEscape       = 53
)

func (k UserKind) quiet() time.Duration {
	switch k {
	case UserClicked:
		return 5 * time.Second
	case UserTyped:
		return 500 * time.Millisecond
	default:
		return 250 * time.Millisecond
	}
}

func (k UserKind) takes() Hands {
	switch k {
	case UserMoved, UserScrolled:
		return OnMouse
	case UserTyped:
		return OnKeys
	default:
		return OnBoth
	}
}

type handState struct {
	last  time.Time
	quiet time.Time
}

// TakeoverTracker tracks real user mouse/keyboard input with split ownership
// (moving the mouse only yields mouse actions; typing yields keyboard actions
// and prevents focus-stealing clicks for 1.5s). Tapping Esc twice invokes
// OnEmergencyStop.
type TakeoverTracker struct {
	now             func() time.Time
	OnEmergencyStop func()

	mu      sync.Mutex
	taken   [2]handState // 0: mouse, 1: keys
	pressed bool
	keyed   time.Time
	lastEsc time.Time
}

func (t *TakeoverTracker) clock() time.Time {
	if t != nil && t.now != nil {
		return t.now()
	}
	return time.Now()
}

// Record ingests one real user input event.
func (t *TakeoverTracker) Record(kind UserKind, keyCode uint16) {
	if t == nil {
		return
	}
	now := t.clock()
	var fireStop bool

	t.mu.Lock()
	switch kind {
	case UserLetGo:
		t.pressed = false
		if t.taken[0].quiet.After(now.Add(250 * time.Millisecond)) {
			t.taken[0].quiet = now.Add(250 * time.Millisecond)
		}
	default:
		if kind == UserClicked {
			t.pressed = true
		}
		if kind == UserTyped {
			t.keyed = now
			if keyCode == kVKEscape {
				if !t.lastEsc.IsZero() && now.Sub(t.lastEsc) <= doubleEscWindow {
					t.lastEsc = time.Time{}
					fireStop = true
				} else {
					t.lastEsc = now
				}
			} else {
				t.lastEsc = time.Time{}
			}
		}
		takes := kind.takes()
		until := now.Add(kind.quiet())
		if takes&OnMouse != 0 {
			t.taken[0].last = now
			if until.After(t.taken[0].quiet) {
				t.taken[0].quiet = until
			}
		}
		if takes&OnKeys != 0 {
			t.taken[1].last = now
			if until.After(t.taken[1].quiet) {
				t.taken[1].quiet = until
			}
		}
	}
	cb := t.OnEmergencyStop
	t.mu.Unlock()

	if fireStop && cb != nil {
		go cb()
	}
}

// CheckAllowed returns ErrUserTakeover if the user currently owns any hand
// required by need (or typed recently when need includes a focus-changing
// click/drag, represented by OnBoth).
func (t *TakeoverTracker) CheckAllowed(need Hands) error {
	if t == nil || need == 0 {
		return nil
	}
	now := t.clock()
	t.mu.Lock()
	defer t.mu.Unlock()

	if need&OnMouse != 0 && (t.pressed || now.Before(t.taken[0].quiet)) {
		return ErrUserTakeover
	}
	if need&OnKeys != 0 && now.Before(t.taken[1].quiet) {
		return ErrUserTakeover
	}
	// A click/drag (OnBoth) must not steal focus while the user is mid-sentence.
	if need == OnBoth && !t.keyed.IsZero() && now.Sub(t.keyed) < keyedRest {
		return ErrUserTakeover
	}
	return nil
}

// ActiveHands reports which hands the user currently holds.
func (t *TakeoverTracker) ActiveHands() Hands {
	if t == nil {
		return 0
	}
	now := t.clock()
	t.mu.Lock()
	defer t.mu.Unlock()
	var h Hands
	if t.pressed || now.Before(t.taken[0].quiet) {
		h |= OnMouse
	}
	if now.Before(t.taken[1].quiet) || (!t.keyed.IsZero() && now.Sub(t.keyed) < keyedRest) {
		h |= OnKeys
	}
	return h
}

// Reset clears recorded takeover windows.
func (t *TakeoverTracker) Reset() {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.taken = [2]handState{}
	t.pressed = false
	t.keyed = time.Time{}
	t.lastEsc = time.Time{}
}
