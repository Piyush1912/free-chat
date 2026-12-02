package rooms

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/v3danth/free-chat/internal/database"
)

// TestStore runs the room SQL against a real test database. It needs
// TEST_MYSQL_DATABASE (ending in _test) plus MYSQL_HOST, _PORT, _USER and
// _PASSWORD; `make test` passes them from .env.
func TestStore(t *testing.T) {
	name := os.Getenv("TEST_MYSQL_DATABASE")
	if !strings.HasSuffix(name, "_test") {
		t.Skip("set TEST_MYSQL_DATABASE to a *_test database to run")
	}
	ctx := context.Background()
	db, err := database.Open(ctx, database.Config{
		Host: os.Getenv("MYSQL_HOST"), Port: os.Getenv("MYSQL_PORT"), User: os.Getenv("MYSQL_USER"),
		Password: os.Getenv("MYSQL_PASSWORD"), Name: name,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	reset := func() {
		if _, err := db.ExecContext(ctx, `DELETE FROM rooms WHERE id <> ?`, Main); err != nil {
			t.Fatal(err)
		}
	}
	reset()
	t.Cleanup(reset)
	s := NewStore(db)

	cricket, err := s.Open(ctx, "Cricket", 0)
	if err != nil || cricket.Slug != "cricket" {
		t.Fatalf("Open = %+v, %v", cricket, err)
	}
	if _, err := s.Open(ctx, "CRICKET!", 0); !errors.Is(err, ErrExists) {
		t.Fatalf("same slug while open: %v", err)
	}
	music, err := s.Open(ctx, "Music", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Rename(ctx, music.ID, "Cricket"); !errors.Is(err, ErrExists) {
		t.Fatalf("rename onto an open room's name: %v", err)
	}
	if _, err := s.Rename(ctx, music.ID, "Music"); err != nil {
		t.Fatalf("rename to the same name: %v", err)
	}

	if err := s.Close(ctx, cricket.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(ctx, cricket.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("close twice: %v", err)
	}
	if _, err := s.Rename(ctx, cricket.ID, "Tennis"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("rename a closed room: %v", err)
	}
	if err := s.Close(ctx, Main); !errors.Is(err, ErrMain) {
		t.Fatalf("close main: %v", err)
	}
	again, err := s.Open(ctx, "cricket", 0)
	if err != nil || again.ID != cricket.ID || again.Name != "cricket" {
		t.Fatalf("reopen = %+v, %v; want the old row back under the new spelling", again, err)
	}

	live, err := s.Live(ctx)
	if err != nil || len(live) != 3 || live[0].ID != Main || live[1].ID != cricket.ID || live[2].ID != music.ID {
		t.Fatalf("Live = %+v, %v", live, err)
	}

	for i := len(live); i < MaxLive; i++ {
		if _, err := s.Open(ctx, "Room "+strconv.Itoa(i), 0); err != nil {
			t.Fatalf("open room %d: %v", i, err)
		}
	}
	if _, err := s.Open(ctx, "One too many", 0); !errors.Is(err, ErrTooMany) {
		t.Fatalf("past the cap: %v", err)
	}
}
