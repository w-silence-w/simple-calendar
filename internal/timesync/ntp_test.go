package timesync

import (
	"testing"
	"time"
)

func TestNTPTimestampAndOffsetMath(t *testing.T) {
	orig := time.Date(2026, 12, 22, 7, 15, 30, 500_000_000, time.UTC)
	secs, frac := toNTPTimestamp(orig)
	got := fromNTPTimestamp(secs, frac)
	diff := got.Sub(orig)
	if diff < -time.Millisecond || diff > time.Millisecond {
		t.Fatalf("round-trip timestamp drift too large: %v", diff)
	}

	// Simulate local clock 200ms behind network clock, with 40ms network RTT
	t1 := orig
	t2 := orig.Add(220 * time.Millisecond) // +200ms offset + 20ms one-way
	t3 := t2.Add(5 * time.Millisecond)     // 5ms server processing
	t4 := t1.Add(45 * time.Millisecond)    // 40ms RTT + 5ms server processing

	offset, rtt := computeOffset(t1, t2, t3, t4)
	if offset != 200*time.Millisecond {
		t.Fatalf("expected offset 200ms, got %v", offset)
	}
	if rtt != 40*time.Millisecond {
		t.Fatalf("expected rtt 40ms, got %v", rtt)
	}
}

func TestShouldAutoApplyOffset(t *testing.T) {
	cases := []struct {
		off  int64
		want bool
	}{
		{0, false},
		{499, false},
		{-499, false},
		{500, true},
		{-500, true},
		{1200, true},
	}
	for _, tc := range cases {
		if got := ShouldAutoApplyOffset(tc.off); got != tc.want {
			t.Fatalf("ShouldAutoApplyOffset(%d) = %v, want %v", tc.off, got, tc.want)
		}
	}
}
