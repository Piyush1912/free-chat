package janitor

import (
	"context"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/database/dbtest"
	"github.com/v3danth/free-chat/internal/id"
)

// TestStoreSQL checks the janitor's deletes on a real database: old
// messages go in batches, guests gone past the cutoff go with their images
// (but not while online), and expired IP bans go.
func TestStoreSQL(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	s := NewSQLiteStore(db)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}

	gone, online, fresh := dbtest.Guest(t, db, "gone", 48*time.Hour), dbtest.Guest(t, db, "here", 48*time.Hour), dbtest.Guest(t, db, "new", 0)
	exec(`INSERT INTO media (owner_id, file_key, sha256, width, height, bytes) VALUES (?, 'k-gone', x'00', 1, 1, 1)`, gone)
	ids := &id.Generator{}
	var first uint64
	for i := range 5 {
		mid := ids.Next()
		if i == 0 {
			first = mid
		}
		exec(`INSERT INTO messages (id, room_id, sender_id, sender_name, body) VALUES (?, 1, ?, 'here', 'hi')`, mid, online)
	}

	if n, err := s.PurgeMessages(ctx, first+1, 10); err != nil || n != 1 {
		t.Fatalf("PurgeMessages = %d, %v", n, err)
	}
	if n, err := s.PurgeMessages(ctx, ids.Next(), 3); err != nil || n != 3 {
		t.Fatalf("a batch of 3 = %d, %v", n, err)
	}

	guests, keys, err := s.ExpireGuests(ctx, time.Now().Add(-24*time.Hour), []uint64{online})
	if err != nil || len(guests) != 1 || guests[0] != gone || len(keys) != 1 || keys[0] != "k-gone" {
		t.Fatalf("ExpireGuests = %v %v %v; want only the offline old guest, with their image key", guests, keys, err)
	}
	var left int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE id IN (?, ?)`, online, fresh).Scan(&left); err != nil || left != 2 {
		t.Fatalf("kept users = %d, %v", left, err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM media`).Scan(&left); err != nil || left != 0 {
		t.Fatalf("media left after its owner went = %d, %v (the cascade)", left, err)
	}

	exec(`INSERT INTO ip_bans (ip_hash, expires_at) VALUES (x'01', datetime('now', '-1 minute')), (x'02', datetime('now', '+1 hour'))`)
	if n, err := s.PurgeExpiredIPBans(ctx); err != nil || n != 1 {
		t.Fatalf("PurgeExpiredIPBans = %d, %v", n, err)
	}
}

// DeleteUser removes one account with everything that points at it, and
// hands back its image keys for the files on disk; nobody else is touched.
func TestDeleteUserSQL(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	s := NewSQLiteStore(db)
	leaving, staying := dbtest.Guest(t, db, "leaving", 0), dbtest.Guest(t, db, "staying", 0)
	for _, q := range []string{
		`INSERT INTO media (owner_id, file_key, sha256, width, height, bytes) VALUES (?, 'k-leaving', x'00', 1, 1, 1)`,
		`INSERT INTO messages (id, room_id, sender_id, sender_name, body) VALUES (1, 1, ?, 'leaving', 'hi')`,
	} {
		if _, err := db.ExecContext(ctx, q, leaving); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	keys, err := s.DeleteUser(ctx, leaving)
	if err != nil || len(keys) != 1 || keys[0] != "k-leaving" {
		t.Fatalf("DeleteUser = %v, %v", keys, err)
	}
	var users, msgs int
	if err := db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM users WHERE id = ?), (SELECT COUNT(*) FROM messages)`, staying).Scan(&users, &msgs); err != nil {
		t.Fatal(err)
	}
	if users != 1 || msgs != 0 {
		t.Fatalf("after delete: other user %d (want 1), messages %d (want 0)", users, msgs)
	}
}
