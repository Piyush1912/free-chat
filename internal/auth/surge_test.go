package auth

import (
	"testing"
	"time"
)

func TestSurgeBitsDoubleTheWorkAsSignupsDouble(t *testing.T) {
	for _, tc := range []struct{ recent, want int }{
		{0, 0}, {50, 0}, {51, 1}, {101, 2}, {201, 3}, {401, 4}, {1000, 5}, {100000, 11},
	} {
		if got := surgeBits(tc.recent, 0); got != tc.want {
			t.Errorf("surgeBits(%d) = %d, want %d", tc.recent, got, tc.want)
		}
	}
}

func TestSurgeBitsFollowTheCalmLevel(t *testing.T) {
	if got := surgeBits(1000, 100_000); got != 0 {
		t.Errorf("1000 sign-ups under a calm level of 100000 = %d bits, want 0", got)
	}
	if got := surgeBits(201, 100); got != 2 {
		t.Errorf("surgeBits(201, 100) = %d, want 2", got)
	}
}

func TestSignupCounterSlidesAcrossWindows(t *testing.T) {
	var c signupCounter
	t0 := time.Unix(1_000_000, 0)
	for range 100 {
		c.add(t0)
	}
	if got := c.recent(t0); got != 100 {
		t.Fatalf("recent at start = %d, want 100", got)
	}
	// Half way into the next window, half of the last window still counts.
	if got := c.recent(t0.Add(surgeWindow + surgeWindow/2)); got != 50 {
		t.Fatalf("recent half a window later = %d, want 50", got)
	}
	if got := c.recent(t0.Add(5 * surgeWindow)); got != 0 {
		t.Fatalf("recent long after = %d, want 0", got)
	}
}
