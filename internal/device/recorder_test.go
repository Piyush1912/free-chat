package device

import (
	"context"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/database/dbtest"
)

// devicesOf counts user's device rows and returns the newest last_seen.
func devicesOf(t *testing.T, r *Repository, user uint64) (int, string) {
	t.Helper()
	var n int
	var newest string
	if err := r.db.QueryRow(`SELECT COUNT(*), COALESCE(MAX(last_seen), '') FROM devices WHERE user_id = ?`, user).Scan(&n, &newest); err != nil {
		t.Fatal(err)
	}
	return n, newest
}

// A browser is written once an hour at most, in batches, and is written
// again after the hour.
func TestRecorderSkipsRecentAndBatches(t *testing.T) {
	db := dbtest.Open(t)
	repo := NewRepository(db)
	rec := NewRecorder(repo)
	ravi := dbtest.Guest(t, db, "ravi", 0)
	signals := ParseSignals(testHash, "a-browser-id-0123456789", "")
	ctx := context.Background()
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)

	rec.Seen(ravi, signals, now)
	if n, _ := devicesOf(t, repo, ravi); n != 0 {
		t.Fatalf("written before the flush: %d rows", n)
	}
	if err := rec.Flush(ctx, now); err != nil {
		t.Fatal(err)
	}
	n, first := devicesOf(t, repo, ravi)
	if n != 1 {
		t.Fatalf("after the flush: %d rows, want 1", n)
	}

	rec.Seen(ravi, signals, now.Add(10*time.Minute)) // a reconnect: skipped
	if err := rec.Flush(ctx, now.Add(10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, seen := devicesOf(t, repo, ravi); seen != first {
		t.Fatalf("a reconnect within the hour was written: %s, was %s", seen, first)
	}

	later := now.Add(2 * time.Hour)
	rec.Seen(ravi, signals, later)
	if err := rec.Flush(ctx, later); err != nil {
		t.Fatal(err)
	}
	if _, seen := devicesOf(t, repo, ravi); seen == first {
		t.Fatal("not written again after the hour")
	}
	rec.mu.Lock()
	defer rec.mu.Unlock()
	if len(rec.written) != 1 {
		t.Fatalf("remembers %d sightings, want 1 (old ones are forgotten)", len(rec.written))
	}
}
