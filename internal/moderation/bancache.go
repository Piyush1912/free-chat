package moderation

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// BanCache keeps the active IP bans in memory. Every signed-in request
// checks the caller's network, and a query for it was a third of the
// database round trips behind GET /me. Bans are added only through BanIP
// and leave only by expiring, so a write-through set, refreshed from the
// table now and then, stays exact for this process. Its size is the
// number of active bans.
type BanCache struct {
	*SQLiteRepository

	mu    sync.RWMutex
	until map[string]time.Time // IP hash -> ban expiry
}

func NewBanCache(repo *SQLiteRepository) *BanCache {
	return &BanCache{SQLiteRepository: repo, until: map[string]time.Time{}}
}

// IsIPBanned answers from memory; it never fails.
func (c *BanCache) IsIPBanned(_ context.Context, ipHash []byte) (bool, error) {
	c.mu.RLock()
	until, ok := c.until[string(ipHash)]
	c.mu.RUnlock()
	return ok && time.Now().Before(until), nil
}

// BanIP saves the ban, then makes it take effect at once.
func (c *BanCache) BanIP(ctx context.Context, ipHash []byte, until time.Time, reason string, actor uint64) error {
	if err := c.SQLiteRepository.BanIP(ctx, ipHash, until, reason, actor); err != nil {
		return err
	}
	c.mu.Lock()
	c.until[string(ipHash)] = later(c.until[string(ipHash)], until)
	c.mu.Unlock()
	return nil
}

// Refresh reloads the active bans. A ban saved while the query ran is kept:
// bans only ever lengthen, so the later expiry of the two always wins.
func (c *BanCache) Refresh(ctx context.Context) error {
	fresh, err := c.activeIPBans(ctx)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.until = mergedBans(fresh, c.until, time.Now())
	return nil
}

// mergedBans is fresh plus every unexpired ban in old, each at the later
// of its two expiries. It fills and returns fresh.
func mergedBans(fresh, old map[string]time.Time, now time.Time) map[string]time.Time {
	for h, until := range old {
		if until.After(now) {
			fresh[h] = later(fresh[h], until)
		}
	}
	return fresh
}

// Run refreshes every interval until ctx ends, which also drops expired
// bans from memory.
func (c *BanCache) Run(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := c.Refresh(ctx); err != nil {
				slog.Warn("refresh IP bans", "err", err)
			}
		}
	}
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
