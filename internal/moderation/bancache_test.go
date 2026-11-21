package moderation

import (
	"context"
	"testing"
	"time"
)

func TestBanCacheExpiry(t *testing.T) {
	c := NewBanCache(nil)
	c.until["live"] = time.Now().Add(time.Hour)
	c.until["over"] = time.Now().Add(-time.Second)
	for h, want := range map[string]bool{"live": true, "over": false, "never": false} {
		if got, _ := c.IsIPBanned(context.Background(), []byte(h)); got != want {
			t.Errorf("IsIPBanned(%s) = %v, want %v", h, got, want)
		}
	}
}

// A ban written while Refresh was reading the table must survive the swap,
// and the longer of two expiries wins.
func TestMergedBans(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	fresh := map[string]time.Time{"a": now.Add(time.Hour), "b": now.Add(time.Hour)}
	old := map[string]time.Time{"b": now.Add(2 * time.Hour), "new": now.Add(time.Minute), "gone": now.Add(-time.Minute)}
	got := mergedBans(fresh, old, now)
	want := map[string]time.Time{"a": now.Add(time.Hour), "b": now.Add(2 * time.Hour), "new": now.Add(time.Minute)}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for h, w := range want {
		if !got[h].Equal(w) {
			t.Errorf("%s: %v, want %v", h, got[h], w)
		}
	}
}
