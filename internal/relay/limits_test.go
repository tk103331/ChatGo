package relay

import (
	"testing"
	"time"
)

func TestRateLimiterSweepsExpiredSources(t *testing.T) {
	now := time.Unix(1000, 0)
	l := newRateLimiter(2, time.Minute)
	l.now = func() time.Time { return now }

	for i := 0; i < 3; i++ {
		if l.allow("source-a") != (i < 2) {
			t.Fatalf("attempt %d allowed = %v, want %v", i, l.allow("source-a"), i < 2)
		}
	}
	l.allow("source-b")

	// Advance past two windows so both old sources become sweepable; the
	// next request runs the periodic sweep while still allowing the new one.
	now = now.Add(3 * time.Minute)
	if !l.allow("source-c") {
		t.Fatal("new source should be allowed")
	}
	l.mu.Lock()
	_, hasA := l.entries["source-a"]
	_, hasB := l.entries["source-b"]
	_, hasC := l.entries["source-c"]
	l.mu.Unlock()
	if hasA || hasB || !hasC {
		t.Fatalf("entries after sweep: a=%v b=%v c=%v", hasA, hasB, hasC)
	}

	// The limit still applies within a fresh window.
	if !l.allow("source-c") || l.allow("source-c") {
		t.Fatal("fixed-window limit is no longer enforced")
	}
}
