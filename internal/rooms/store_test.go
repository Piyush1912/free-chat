package rooms

import (
	"context"
	"errors"
	"strconv"
	"testing"

	"github.com/v3danth/free-chat/internal/database/dbtest"
)

// TestStore runs the room SQL against a fresh database.
func TestStore(t *testing.T) {
	ctx := context.Background()
	s := NewStore(dbtest.Open(t))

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
