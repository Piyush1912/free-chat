package database_test

import (
	"context"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/database/dbtest"
)

const userQuery = `SELECT id, kind, name, gender, age, created_at FROM users WHERE id = ?`

func BenchmarkQueryReparsed(b *testing.B) {
	db := dbtest.Open(b)
	id := dbtest.Guest(b, db, "ravi", time.Minute)
	ctx := context.Background()
	var (
		uid, age          int64
		kind, name, g, at string
	)
	for b.Loop() {
		if err := db.QueryRowContext(ctx, userQuery, id).Scan(&uid, &kind, &name, &g, &age, &at); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkQueryPrepared(b *testing.B) {
	db := dbtest.Open(b)
	id := dbtest.Guest(b, db, "ravi", time.Minute)
	ctx := context.Background()
	stmt, err := db.PrepareContext(ctx, userQuery)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = stmt.Close() })
	var (
		uid, age          int64
		kind, name, g, at string
	)
	for b.Loop() {
		if err := stmt.QueryRowContext(ctx, id).Scan(&uid, &kind, &name, &g, &age, &at); err != nil {
			b.Fatal(err)
		}
	}
}
