package computeruse

import (
	"context"
	"image"
	"sync"
	"time"
)

const (
	// stillnessApart is the stride in pixels between sampled points.
	stillnessApart = 4
	// stillnessShade is the minimum luminance delta (out of 255) that counts
	// as a pixel change.
	stillnessShade = 8
	// stillnessLittle is the reciprocal of the maximum fraction of sampled
	// pixels allowed to change while still counting the screen as settled
	// (1/400 ignores blinking text cursors and small spinners).
	stillnessLittle = 400
)

// StillnessTracker tracks how long a sequence of frames has stayed visually
// unchanged, ignoring tiny localized animations such as blinking text cursors.
type StillnessTracker struct {
	mu       sync.Mutex
	was, now []byte
	at       time.Time
}

// Feed samples img (any image.Image; fast-paths *image.RGBA) and updates the
// last-changed timestamp when more than 1/400 of sampled points changed.
func (s *StillnessTracker) Feed(img image.Image, at time.Time) bool {
	if img == nil {
		return false
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.now = s.now[:0]

	if rgba, ok := img.(*image.RGBA); ok {
		for y := stillnessApart / 2; y < h; y += stillnessApart {
			off := (b.Min.Y+y-rgba.Rect.Min.Y)*rgba.Stride + (b.Min.X-rgba.Rect.Min.X)*4
			for x := stillnessApart / 2; x < w; x += stillnessApart {
				p := off + x*4
				if p+2 >= len(rgba.Pix) {
					break
				}
				luma := (int(rgba.Pix[p]) + 2*int(rgba.Pix[p+1]) + int(rgba.Pix[p+2])) / 4
				s.now = append(s.now, byte(luma))
			}
		}
	} else {
		for y := stillnessApart / 2; y < h; y += stillnessApart {
			for x := stillnessApart / 2; x < w; x += stillnessApart {
				r, g, bl, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
				luma := (int(r>>8) + 2*int(g>>8) + int(bl>>8)) / 4
				s.now = append(s.now, byte(luma))
			}
		}
	}

	if !s.at.IsZero() && len(s.was) == len(s.now) && len(s.now) > 0 {
		changed := 0
		for i, v := range s.now {
			d := int(v) - int(s.was[i])
			if d > stillnessShade || d < -stillnessShade {
				changed++
			}
		}
		if changed*stillnessLittle < len(s.now) {
			return false
		}
	}
	s.was, s.now, s.at = s.now, s.was, at
	return true
}

// Since returns how long the screen has been still relative to now, or -1 if
// no frame has been fed yet.
func (s *StillnessTracker) Since(now time.Time) time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.at.IsZero() {
		return -1
	}
	d := now.Sub(s.at)
	if d < 0 {
		return 0
	}
	return d
}

// Reset clears previous frame state.
func (s *StillnessTracker) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.was, s.now, s.at = nil, nil, time.Time{}
}

// WaitSettled repeatedly calls sample until the screen has stayed still for
// quiet, or until maxWait has elapsed, returning the last sampled image.
func WaitSettled(ctx context.Context, quiet, maxWait, interval time.Duration, sample func(context.Context) (image.Image, error)) (image.Image, error) {
	if maxWait <= 0 || quiet <= 0 {
		return sample(ctx)
	}
	if interval <= 0 {
		interval = 75 * time.Millisecond
	}
	var tracker StillnessTracker
	deadline := time.Now().Add(maxWait)
	var last image.Image
	for {
		if err := ctx.Err(); err != nil {
			return last, err
		}
		img, err := sample(ctx)
		if err != nil {
			if last != nil {
				return last, nil
			}
			return nil, err
		}
		last = img
		now := time.Now()
		tracker.Feed(img, now)
		if tracker.Since(now) >= quiet || !now.Before(deadline) {
			return last, nil
		}
		sleep := interval
		if rem := time.Until(deadline); rem < sleep {
			sleep = rem
		}
		t := time.NewTimer(sleep)
		select {
		case <-ctx.Done():
			t.Stop()
			return last, ctx.Err()
		case <-t.C:
		}
	}
}
