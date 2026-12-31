package computeruse

import (
	"fmt"
	"strings"
)

// Mod is a bitmask of keyboard modifier keys.
type Mod uint8

const (
	ModShift Mod = 1 << iota
	ModControl
	ModOption
	ModCmd
	ModFn
)

// Names returns canonical lowercase names for all set modifiers.
func (m Mod) Names() []string {
	var out []string
	if m&ModCmd != 0 {
		out = append(out, "cmd")
	}
	if m&ModControl != 0 {
		out = append(out, "ctrl")
	}
	if m&ModOption != 0 {
		out = append(out, "option")
	}
	if m&ModShift != 0 {
		out = append(out, "shift")
	}
	if m&ModFn != 0 {
		out = append(out, "fn")
	}
	return out
}

// KeySpec describes a resolved macOS virtual key code and modifier metadata.
type KeySpec struct {
	Code  uint16
	Mod   Mod  // non-zero when the key itself is a modifier
	Shift bool // whether producing this character on US layout requires Shift
}

// Bare strips Shift metadata when holding/releasing a physical key.
func (k KeySpec) Bare() KeySpec {
	k.Shift = false
	return k
}

// Chord is a parsed key combination (e.g. "cmd+shift+p").
type Chord struct {
	Mods Mod
	Key  string // empty when the chord consists solely of modifiers
}

// ParseChord splits a shortcut string like "cmd+shift+p", "enter", or "cmd++"
// into modifier flags and the target key name.
func ParseChord(combo string) (Chord, error) {
	parts := splitChordKeys(combo)
	if len(parts) == 0 {
		return Chord{}, fmt.Errorf("按键不能为空")
	}
	var c Chord
	for i, raw := range parts {
		low := strings.ToLower(strings.TrimSpace(raw))
		if low == "" {
			continue
		}
		isLast := i == len(parts)-1
		if m, ok := parseModName(low); ok && !isLast {
			c.Mods |= m
			continue
		}
		if !isLast {
			return Chord{}, fmt.Errorf("不支持的修饰键: %s", raw)
		}
		c.Key = low
	}
	if c.Key == "" {
		return Chord{}, fmt.Errorf("按键不能为空")
	}
	return c, nil
}

// splitChordKeys splits "cmd+shift+p" while preserving leading "+" or "cmd++".
func splitChordKeys(s string) []string {
	var out []string
	for s = strings.TrimSpace(s); s != ""; {
		i := strings.IndexByte(s[1:], '+')
		if i < 0 {
			return append(out, s)
		}
		out = append(out, strings.TrimSpace(s[:i+1]))
		s = strings.TrimSpace(s[i+2:])
	}
	return out
}

func parseModName(s string) (Mod, bool) {
	switch s {
	case "cmd", "command", "meta", "super", "win":
		return ModCmd, true
	case "ctrl", "control":
		return ModControl, true
	case "alt", "opt", "option":
		return ModOption, true
	case "shift":
		return ModShift, true
	case "fn", "function":
		return ModFn, true
	}
	return 0, false
}

// modKeyCodes maps modifier flags to macOS virtual key codes.
var modKeyCodes = []struct {
	mod  Mod
	code uint16
}{
	{ModCmd, 55},
	{ModShift, 56},
	{ModOption, 58},
	{ModControl, 59},
	{ModFn, 63},
}

// darwinNamedKeys maps canonical key names and aliases to macOS kVK virtual
// keycodes (ANSI US layout for letters/digits/punctuation).
var darwinNamedKeys = map[string]KeySpec{
	// Modifiers
	"cmd": {Code: 55, Mod: ModCmd}, "command": {Code: 55, Mod: ModCmd}, "meta": {Code: 55, Mod: ModCmd}, "super": {Code: 55, Mod: ModCmd},
	"shift": {Code: 56, Mod: ModShift},
	"option": {Code: 58, Mod: ModOption}, "opt": {Code: 58, Mod: ModOption}, "alt": {Code: 58, Mod: ModOption},
	"ctrl": {Code: 59, Mod: ModControl}, "control": {Code: 59, Mod: ModControl},
	"fn": {Code: 63, Mod: ModFn}, "function": {Code: 63, Mod: ModFn},

	// Special keys
	"return": {Code: 36}, "enter": {Code: 36},
	"tab": {Code: 48},
	"space": {Code: 49}, " ": {Code: 49},
	"delete": {Code: 51}, "backspace": {Code: 51},
	"forwarddelete": {Code: 117}, "del": {Code: 117},
	"escape": {Code: 53}, "esc": {Code: 53},
	"capslock": {Code: 57},
	"home": {Code: 115}, "end": {Code: 119},
	"pageup": {Code: 116}, "pgup": {Code: 116},
	"pagedown": {Code: 121}, "pgdn": {Code: 121},
	"left": {Code: 123}, "arrowleft": {Code: 123},
	"right": {Code: 124}, "arrowright": {Code: 124},
	"down": {Code: 125}, "arrowdown": {Code: 125},
	"up": {Code: 126}, "arrowup": {Code: 126},

	// Function keys
	"f1": {Code: 122}, "f2": {Code: 120}, "f3": {Code: 99}, "f4": {Code: 118},
	"f5": {Code: 96}, "f6": {Code: 97}, "f7": {Code: 98}, "f8": {Code: 100},
	"f9": {Code: 101}, "f10": {Code: 109}, "f11": {Code: 103}, "f12": {Code: 111},

	// Letters (ANSI)
	"a": {Code: 0}, "s": {Code: 1}, "d": {Code: 2}, "f": {Code: 3}, "h": {Code: 4},
	"g": {Code: 5}, "z": {Code: 6}, "x": {Code: 7}, "c": {Code: 8}, "v": {Code: 9},
	"b": {Code: 11}, "q": {Code: 12}, "w": {Code: 13}, "e": {Code: 14}, "r": {Code: 15},
	"y": {Code: 16}, "t": {Code: 17}, "o": {Code: 31}, "u": {Code: 32}, "i": {Code: 34},
	"p": {Code: 35}, "l": {Code: 37}, "j": {Code: 38}, "k": {Code: 40}, "n": {Code: 45},
	"m": {Code: 46},

	// Digits
	"1": {Code: 18}, "2": {Code: 19}, "3": {Code: 20}, "4": {Code: 21}, "6": {Code: 22},
	"5": {Code: 23}, "9": {Code: 25}, "7": {Code: 26}, "8": {Code: 28}, "0": {Code: 29},

	// Punctuation (ANSI)
	"=": {Code: 24}, "equal": {Code: 24},
	"-": {Code: 27}, "minus": {Code: 27},
	"]": {Code: 30}, "[": {Code: 33},
	"'": {Code: 39}, ";": {Code: 41}, "\\": {Code: 42},
	",": {Code: 43}, "comma": {Code: 43},
	"/": {Code: 44}, "slash": {Code: 44},
	".": {Code: 47}, "period": {Code: 47},
	"`": {Code: 50}, "grave": {Code: 50},
	"+": {Code: 24, Shift: true}, "plus": {Code: 24, Shift: true},
	"_": {Code: 27, Shift: true}, "!": {Code: 18, Shift: true}, "@": {Code: 19, Shift: true},
	"#": {Code: 20, Shift: true}, "$": {Code: 21, Shift: true}, "%": {Code: 23, Shift: true},
	"^": {Code: 22, Shift: true}, "&": {Code: 26, Shift: true}, "*": {Code: 28, Shift: true},
	"(": {Code: 25, Shift: true}, ")": {Code: 29, Shift: true},
	"{": {Code: 33, Shift: true}, "}": {Code: 30, Shift: true}, "|": {Code: 42, Shift: true},
	":": {Code: 41, Shift: true}, "\"": {Code: 39, Shift: true},
	"<": {Code: 43, Shift: true}, ">": {Code: 47, Shift: true}, "?": {Code: 44, Shift: true},
	"~": {Code: 50, Shift: true},
}

// ResolveDarwinKey resolves a key name or single character to a macOS virtual
// keycode. If layout is non-nil it consults the live keyboard layout first for
// single characters.
func ResolveDarwinKey(name string, layout func(rune) (uint16, bool, bool)) (KeySpec, bool) {
	low := strings.ToLower(strings.TrimSpace(name))
	if low == "" {
		return KeySpec{}, false
	}
	if rs := []rune(name); len(rs) == 1 && layout != nil {
		if code, shift, ok := layout(rs[0]); ok {
			return KeySpec{Code: code, Shift: shift}, true
		}
	}
	if k, ok := darwinNamedKeys[low]; ok {
		return k, true
	}
	return KeySpec{}, false
}

// IsDeniedShortcut reports whether pressing key with mods would lock the Mac
// or log the user out (Ctrl+Cmd+Q, Shift+Cmd+Q, Option+Shift+Cmd+Q).
func IsDeniedShortcut(mods Mod, k KeySpec, cmdQ func(uint16) bool) bool {
	if k.Mod != 0 {
		return false
	}
	eff := mods &^ ModFn
	switch eff {
	case ModCmd | ModControl, ModCmd | ModShift, ModCmd | ModShift | ModOption:
	default:
		return false
	}
	if k.Code == 12 { // ANSI Q
		return true
	}
	if cmdQ != nil && cmdQ(k.Code) {
		return true
	}
	return false
}

// IsSelfQuitShortcut reports whether pressing key with mods would quit or close
// ChatGo itself (Cmd+Q / Cmd+W) when ChatGo is the frontmost application.
func IsSelfQuitShortcut(mods Mod, k KeySpec, cmdQ func(uint16) bool) bool {
	if k.Mod != 0 {
		return false
	}
	eff := mods &^ ModFn
	if eff != ModCmd {
		return false
	}
	if k.Code == 12 || k.Code == 13 { // ANSI Q or W
		return true
	}
	return cmdQ != nil && cmdQ(k.Code)
}
