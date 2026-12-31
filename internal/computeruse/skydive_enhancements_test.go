package computeruse

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"math"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestGridOfModels(t *testing.T) {
	cases := []struct {
		model string
		want  int
	}{
		{"gemini-2.5-pro", 1000},
		{"google/gemini-3-flash", 1000},
		{"qwen3-vl-plus", 1000},
		{"qwen3.5-vl", 1000},
		{"qwen2.5-vl-72b", 0},
		{"glm-4.6v", 1000},
		{"glm-4.5", 0},
		{"claude-sonnet-4-5", 0},
		{"gpt-5", 0},
	}
	for _, tc := range cases {
		if got := GridOf(tc.model); got != tc.want {
			t.Errorf("GridOf(%q) = %d, want %d", tc.model, got, tc.want)
		}
	}
}

func TestFrameMapModelPoint(t *testing.T) {
	f := Frame{
		Width:   1280,
		Height:  800,
		Display: Rect{X: 0, Y: 0, W: 1920, H: 1200},
	}
	// Pixel mode (grid=0): center of 1280x800 -> center of 1920x1200.
	gx, gy, err := f.MapModelPoint(640, 400, 0)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(gx-960) > 0.01 || math.Abs(gy-600) > 0.01 {
		t.Fatalf("pixel map = (%.2f, %.2f), want (960, 600)", gx, gy)
	}
	// Normalized 0..1000 mode (Gemini / Qwen3+ / GLM-V).
	gx, gy, err = f.MapModelPoint(500, 250, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(gx-960) > 0.01 || math.Abs(gy-300) > 0.01 {
		t.Fatalf("grid map = (%.2f, %.2f), want (960, 300)", gx, gy)
	}
	// Out-of-bounds is rejected.
	if _, _, err := f.MapModelPoint(1300, 400, 0); err == nil {
		t.Fatal("expected out-of-bounds pixel error")
	}
	if _, _, err := f.MapModelPoint(1001, 500, 1000); err == nil {
		t.Fatal("expected out-of-bounds grid error")
	}
}

func TestDeniedShortcutsAndChordParsing(t *testing.T) {
	ch, err := ParseChord("cmd+shift+p")
	if err != nil {
		t.Fatal(err)
	}
	if ch.Mods != ModCmd|ModShift || ch.Key != "p" {
		t.Fatalf("chord = %+v", ch)
	}
	chPlus, err := ParseChord("cmd++")
	if err != nil || chPlus.Mods != ModCmd || chPlus.Key != "+" {
		t.Fatalf("cmd++ chord = %+v, err=%v", chPlus, err)
	}

	qSpec, _ := ResolveDarwinKey("q", nil)
	if !IsDeniedShortcut(ModCmd|ModControl, qSpec, nil) {
		t.Fatal("Ctrl+Cmd+Q must be denied")
	}
	if !IsDeniedShortcut(ModCmd|ModShift, qSpec, nil) {
		t.Fatal("Shift+Cmd+Q must be denied")
	}
	if IsDeniedShortcut(ModCmd, qSpec, nil) {
		t.Fatal("plain Cmd+Q should not be treated as system lock/logout")
	}
	// Layout-remapped Q (e.g. Dvorak - QWERTY Cmd).
	xSpec, _ := ResolveDarwinKey("x", nil)
	if !IsDeniedShortcut(ModCmd|ModControl, xSpec, func(code uint16) bool { return code == xSpec.Code }) {
		t.Fatal("layout-remapped Ctrl+Cmd+Q must be denied")
	}
}

func TestStillnessIgnoresBlinkingCursor(t *testing.T) {
	base := image.NewRGBA(image.Rect(0, 0, 400, 400))
	for y := 0; y < 400; y++ {
		for x := 0; x < 400; x++ {
			base.SetRGBA(x, y, color.RGBA{200, 200, 200, 255})
		}
	}
	blink := image.NewRGBA(image.Rect(0, 0, 400, 400))
	copy(blink.Pix, base.Pix)
	// Tiny 4x12 cursor blink (< 1/400 of 400x400).
	for y := 10; y < 22; y++ {
		for x := 10; x < 14; x++ {
			blink.SetRGBA(x, y, color.RGBA{0, 0, 0, 255})
		}
	}
	big := image.NewRGBA(image.Rect(0, 0, 400, 400))
	copy(big.Pix, base.Pix)
	for y := 0; y < 100; y++ {
		for x := 0; x < 100; x++ {
			big.SetRGBA(x, y, color.RGBA{20, 20, 20, 255})
		}
	}

	var st StillnessTracker
	t0 := time.Unix(1000, 0)
	if !st.Feed(base, t0) {
		t.Fatal("first frame should count as changed")
	}
	if st.Feed(blink, t0.Add(100*time.Millisecond)) {
		t.Fatal("tiny cursor blink should not reset stillness")
	}
	if got := st.Since(t0.Add(200 * time.Millisecond)); got != 200*time.Millisecond {
		t.Fatalf("still since = %v, want 200ms", got)
	}
	if !st.Feed(big, t0.Add(250*time.Millisecond)) {
		t.Fatal("large UI change should reset stillness")
	}
	if got := st.Since(t0.Add(250 * time.Millisecond)); got != 0 {
		t.Fatalf("still since after big change = %v, want 0", got)
	}
}

func TestTakeoverSplitHandsAndDoubleEsc(t *testing.T) {
	now := time.Unix(2000, 0)
	var stopped atomic.Bool
	tr := &TakeoverTracker{
		now:             func() time.Time { return now },
		OnEmergencyStop: func() { stopped.Store(true) },
	}

	// Mouse movement blocks mouse actions, NOT keyboard actions.
	tr.Record(UserMoved, 0)
	if !errors.Is(tr.CheckAllowed(OnMouse), ErrUserTakeover) {
		t.Fatal("mouse move should block OnMouse")
	}
	if err := tr.CheckAllowed(OnKeys); err != nil {
		t.Fatalf("mouse move should not block OnKeys: %v", err)
	}

	// After 300ms mouse quiet expires.
	now = now.Add(300 * time.Millisecond)
	if err := tr.CheckAllowed(OnMouse); err != nil {
		t.Fatalf("mouse should be allowed after quiet window: %v", err)
	}

	// Typing blocks OnKeys for 500ms and focus-changing clicks (OnBoth) for 1500ms.
	tr.Record(UserTyped, 0)
	if !errors.Is(tr.CheckAllowed(OnKeys), ErrUserTakeover) {
		t.Fatal("typing should block OnKeys")
	}
	now = now.Add(600 * time.Millisecond)
	if err := tr.CheckAllowed(OnKeys); err != nil {
		t.Fatalf("keys should be allowed after 600ms: %v", err)
	}
	if !errors.Is(tr.CheckAllowed(OnBoth), ErrUserTakeover) {
		t.Fatal("click (OnBoth) should still be blocked within 1.5s keyedRest")
	}
	now = now.Add(time.Second)
	if err := tr.CheckAllowed(OnBoth); err != nil {
		t.Fatalf("click should be allowed after keyedRest: %v", err)
	}

	// Double Esc within 1s fires emergency stop.
	tr.Record(UserTyped, kVKEscape)
	now = now.Add(200 * time.Millisecond)
	tr.Record(UserTyped, kVKEscape)
	deadline := time.Now().Add(time.Second)
	for !stopped.Load() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !stopped.Load() {
		t.Fatal("double Esc did not trigger OnEmergencyStop")
	}
}

func TestExecuteBatchMapsCoordsAndShortCircuitsOnTakeover(t *testing.T) {
	now := time.Unix(3000, 0)
	tr := &TakeoverTracker{now: func() time.Time { return now }}
	var calls [][]string
	svc := &Service{
		Takeover: tr,
		Run: func(ctx context.Context, name string, args ...string) (string, error) {
			calls = append(calls, append([]string{name}, args...))
			return "", nil
		},
	}
	frame := Frame{Width: 1000, Height: 500, Display: Rect{X: 0, Y: 0, W: 2000, H: 1000}}
	x, y := 500.0, 250.0
	res, err := svc.ExecuteBatch(context.Background(), []BatchAction{
		{Do: "click", X: &x, Y: &y},
		{Do: "type", Text: "chatgo"},
		{Do: "key", Key: "enter"},
	}, frame, 1000)
	if err != nil {
		t.Fatalf("batch failed: %v", err)
	}
	if res.Completed != 3 || len(calls) != 3 {
		t.Fatalf("res=%+v calls=%v", res, calls)
	}
	// Grid (500, 250) on 2000x1000 display -> (1000, 250).
	first := strings.Join(calls[0], " ")
	if !strings.Contains(first, "1000") || !strings.Contains(first, "250") {
		t.Fatalf("mapped coords missing from first call: %s", first)
	}

	// Now simulate user moving mouse: batch must abort before running click.
	tr.Record(UserMoved, 0)
	res2, err := svc.ExecuteBatch(context.Background(), []BatchAction{
		{Do: "click", X: &x, Y: &y},
		{Do: "type", Text: "should-not-run"},
	}, frame, 1000)
	if !errors.Is(err, ErrUserTakeover) || res2.StoppedBy != "user_takeover" || res2.Completed != 0 {
		t.Fatalf("expected user takeover abort, got res=%+v err=%v", res2, err)
	}
}

func TestBatchActionTolerantJSONParsing(t *testing.T) {
	raw := `[
		{"do":"click","x":"500","y":"250.5","count":"2","modifiers":"cmd+shift"},
		{"do":"wait","seconds":"0.8"},
		{"action":"wait","duration":"1.2s"},
		{"do":"scroll","direction":"down","pages":"0.5","delta":"-3","dx":"10","dy":"20"}
	]`
	var acts []BatchAction
	if err := json.Unmarshal([]byte(raw), &acts); err != nil {
		t.Fatalf("unmarshal tolerant batch actions: %v", err)
	}
	if len(acts) != 4 {
		t.Fatalf("len=%d, want 4", len(acts))
	}
	if acts[0].X == nil || *acts[0].X != 500 || acts[0].Y == nil || *acts[0].Y != 250.5 || acts[0].Count != 2 {
		t.Fatalf("step 0 = %+v", acts[0])
	}
	if len(acts[0].Modifiers) != 2 || acts[0].Modifiers[0] != "cmd" || acts[0].Modifiers[1] != "shift" {
		t.Fatalf("step 0 modifiers = %+v", acts[0].Modifiers)
	}
	if acts[1].Seconds == nil || *acts[1].Seconds != 0.8 {
		t.Fatalf("step 1 seconds = %+v", acts[1].Seconds)
	}
	if acts[2].Do != "wait" || acts[2].Seconds == nil || *acts[2].Seconds != 1.2 {
		t.Fatalf("step 2 = %+v", acts[2])
	}
	if acts[3].Pages == nil || *acts[3].Pages != 0.5 || acts[3].Delta != -3 || acts[3].DX != 10 || acts[3].DY != 20 {
		t.Fatalf("step 3 = %+v", acts[3])
	}
}

func TestIsSelfQuitShortcut(t *testing.T) {
	if !IsSelfQuitShortcut(ModCmd, KeySpec{Code: 12}, nil) {
		t.Fatal("Cmd+Q should be flagged as self-quit")
	}
	if !IsSelfQuitShortcut(ModCmd, KeySpec{Code: 13}, nil) {
		t.Fatal("Cmd+W should be flagged as self-quit")
	}
	if IsSelfQuitShortcut(ModCmd, KeySpec{Code: 8}, nil) {
		t.Fatal("Cmd+C should not be flagged as self-quit")
	}
	if IsSelfQuitShortcut(ModCmd|ModShift, KeySpec{Code: 13}, nil) {
		t.Fatal("Shift+Cmd+W should not be flagged as plain Cmd+W")
	}
	if !IsSelfQuitShortcut(ModCmd, KeySpec{Code: 39}, func(code uint16) bool { return code == 39 }) {
		t.Fatal("layout-remapped Cmd+Q should be flagged as self-quit")
	}
}
