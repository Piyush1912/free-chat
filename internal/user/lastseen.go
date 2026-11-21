package user

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// LastSeen batches last_seen_at writes. Every connect and disconnect
// marked the user seen with its own UPDATE, so a reconnect storm after a
// deploy was thousands of single-row writes. The time only decides when an
// idle guest expires (after days), so being a few seconds late costs
// nothing; ids are collected in a set and written in one statement per
// interval.
type LastSeen struct {
	repo batchToucher
	done chan struct{}

	mu      sync.Mutex
	pending map[uint64]struct{}
	// spare is the previous interval's set, emptied and reused, and ids the
	// reused list handed to the database, so flushing allocates nothing.
	spare map[uint64]struct{}
	ids   []uint64
}

// batchToucher is the one Repository method LastSeen needs, so tests can
// count its batches without a whole repository.
type batchToucher interface {
	TouchMany(ctx context.Context, ids []uint64) error
}

func NewLastSeen(repo batchToucher) *LastSeen {
	return &LastSeen{repo: repo, done: make(chan struct{}), pending: map[uint64]struct{}{}, spare: map[uint64]struct{}{}}
}

// Touch marks id seen now; it is written at the next flush.
func (l *LastSeen) Touch(_ context.Context, id uint64) error {
	l.mu.Lock()
	l.pending[id] = struct{}{}
	l.mu.Unlock()
	return nil
}

// Flush writes everyone marked since the last flush. Run is the only
// caller outside tests, so the reused list is never shared.
func (l *LastSeen) Flush(ctx context.Context) error {
	l.mu.Lock()
	batch := l.pending
	l.pending, l.spare = l.spare, batch
	l.mu.Unlock()
	if len(batch) == 0 {
		return nil
	}
	l.ids = l.ids[:0]
	for id := range batch {
		l.ids = append(l.ids, id)
	}
	clear(batch)
	return l.repo.TouchMany(ctx, l.ids)
}

// Run flushes every interval until ctx ends, then once more, so nobody
// seen before shutdown is lost. Done is closed after that last write.
func (l *LastSeen) Run(ctx context.Context, interval time.Duration) {
	defer close(l.done)
	t := time.NewTicker(interval)
	defer t.Stop()
	flush := func(ctx context.Context) {
		fctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		if err := l.Flush(fctx); err != nil {
			slog.Warn("write last seen", "err", err)
		}
	}
	for {
		select {
		case <-t.C:
			flush(ctx)
		case <-ctx.Done():
			flush(context.Background())
			return
		}
	}
}

// Done is closed once Run has written its last batch.
func (l *LastSeen) Done() <-chan struct{} { return l.done }
