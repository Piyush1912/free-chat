// Package dbtest gives each test its own fresh database file, so database
// tests need no server and no setup and run in plain `go test`.
package dbtest

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/database"
)

// Open makes an empty database with the schema in t's temp directory and
// closes it when t ends.
func Open(t testing.TB) *sql.DB {
	t.Helper()
	db, err := database.Open(context.Background(), database.Config{Path: filepath.Join(t.TempDir(), "drift.db")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// Guest inserts a guest called name, made createdAgo ago, and returns its id.
func Guest(t testing.TB, db *sql.DB, name string, createdAgo time.Duration) uint64 {
	t.Helper()
	at := database.Time(time.Now().Add(-createdAgo))
	res, err := db.ExecContext(context.Background(), `
		INSERT INTO users (kind, name, name_key, gender, age, created_at, last_seen_at)
		VALUES ('guest', ?, ?, 'other', 25, ?, ?)`, name, name, at, at)
	if err != nil {
		t.Fatal(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return uint64(id)
}
