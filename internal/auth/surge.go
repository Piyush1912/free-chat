package auth

import (
	"sync"
	"time"
)

// surgeWindow is how far back sign-ups count toward a surge.
const surgeWindow = 10 * time.Minute

// DefaultCalmSignups is the number of sign-ups in surgeWindow that needs
// no extra work: well above a normal night, well below a bot run.
const DefaultCalmSignups = 50

// surgeBits is how many bits harder the proof of work gets after recent
// sign-ups in the last window: one more bit (twice the work) each time the
// count doubles past calm. A thousand bots pay up to 16 times the work
// for every account; pow.MaxDifficulty caps it.
func surgeBits(recent, calm int) int {
	if calm <= 0 {
		calm = DefaultCalmSignups
	}
	bits := 0
	for limit := calm; recent > limit; limit *= 2 {
		bits++
	}
	return bits
}

// signupCounter counts sign-ups across the whole site in fixed windows,
// so a surge from many clean addresses still raises the cost.
type signupCounter struct {
	mu    sync.Mutex
	start time.Time
	prev  int
	count int
}

// add counts one sign-up at now.
func (c *signupCounter) add(now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.roll(now)
	c.count++
}

// recent is the sign-ups in about the last window: this window plus the
// part of the previous one it still overlaps, so the count never drops to
// zero just because a window began.
func (c *signupCounter) recent(now time.Time) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.roll(now)
	left := surgeWindow - now.Sub(c.start)
	return c.count + int(int64(c.prev)*int64(left)/int64(surgeWindow))
}

// roll starts a new window once the current one has passed.
func (c *signupCounter) roll(now time.Time) {
	switch elapsed := now.Sub(c.start); {
	case elapsed < surgeWindow:
	case elapsed < 2*surgeWindow:
		c.start, c.prev, c.count = c.start.Add(surgeWindow), c.count, 0
	default:
		c.start, c.prev, c.count = now, 0, 0
	}
}
