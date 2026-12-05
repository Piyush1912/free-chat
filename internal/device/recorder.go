package device

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/v3danth/free-chat/internal/database"
)

// skipFor is how long a browser already recorded is not written again.
// Its last_seen only needs to be good to the hour: suspects are listed for
// a week, and devices are kept for days.
const skipFor = time.Hour

// sighting is one signal one account connected with.
type sighting struct {
	user uint64
	kind Kind
	hash string
}

// Recorder records the devices people connect with, off the connect path
// and in batches. Each connect used to write two rows in two transactions;
// after a restart, everyone reconnecting at once queued thousands of writes
// on SQLite's one writer. Now a browser seen in the last hour is skipped,
// and the rest are written every few seconds in one transaction.
type Recorder struct {
	repo *Repository

	mu      sync.Mutex
	pending map[sighting]time.Time
	written map[sighting]time.Time // when each was last written
}

func NewRecorder(repo *Repository) *Recorder {
	return &Recorder{repo: repo, pending: map[sighting]time.Time{}, written: map[sighting]time.Time{}}
}

// Seen notes that user connected with s at now.
func (r *Recorder) Seen(user uint64, s Signals, now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for kind, hash := range s {
		k := sighting{user: user, kind: kind, hash: string(hash)}
		if at, ok := r.written[k]; ok && now.Sub(at) < skipFor {
			continue
		}
		r.pending[k] = now
	}
}

// Flush writes what was noted since the last flush, and forgets written
// sightings old enough to be written again, so memory stays bounded by an
// hour of browsers.
func (r *Recorder) Flush(ctx context.Context, now time.Time) error {
	r.mu.Lock()
	batch := r.pending
	r.pending = make(map[sighting]time.Time, len(batch))
	for k, at := range r.written {
		if now.Sub(at) >= skipFor {
			delete(r.written, k)
		}
	}
	r.mu.Unlock()
	if len(batch) == 0 {
		return nil
	}
	if err := r.repo.seenMany(ctx, batch); err != nil {
		return err
	}
	r.mu.Lock()
	for k, at := range batch {
		r.written[k] = at
	}
	r.mu.Unlock()
	return nil
}

// Run flushes every interval until ctx ends. The last few seconds are not
// written at shutdown: a last_seen a little old is harmless, and the
// database may already be closing.
func (r *Recorder) Run(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			fctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			if err := r.Flush(fctx, time.Now()); err != nil {
				slog.Warn("record devices", "err", err)
			}
			cancel()
		}
	}
}

// seenMany writes a batch of sightings in one transaction.
func (r *Repository) seenMany(ctx context.Context, batch map[sighting]time.Time) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // a no-op once committed
	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO devices (user_id, kind, hash, last_seen) VALUES (?, ?, ?, ?)
		ON CONFLICT (user_id, kind, hash) DO UPDATE SET last_seen = excluded.last_seen`)
	if err != nil {
		return err
	}
	defer func() { _ = stmt.Close() }()
	for k, at := range batch {
		if _, err := stmt.ExecContext(ctx, k.user, string(k.kind), []byte(k.hash), database.Time(at)); err != nil {
			return fmt.Errorf("record device of %d: %w", k.user, err)
		}
	}
	return tx.Commit()
}
