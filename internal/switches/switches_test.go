package switches

import (
	"context"
	"errors"
	"testing"

	"github.com/v3danth/free-chat/internal/apperr"
	"github.com/v3danth/free-chat/internal/database/dbtest"
)

func TestSwitchesSurviveARestart(t *testing.T) {
	db := dbtest.Open(t)
	ctx := context.Background()
	b, err := Load(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range All {
		if err := b.Check(n); err != nil {
			t.Fatalf("%s off on a new board: %v", n, err)
		}
	}
	if err := b.Set(ctx, Signups, true, 0); err != nil {
		t.Fatal(err)
	}
	e, ok := apperr.As(b.Check(Signups))
	if !ok || e.Kind != apperr.Paused {
		t.Fatalf("signups off: %v", b.Check(Signups))
	}
	if b.Check(Guests) != nil {
		t.Fatal("one switch turned another off")
	}

	again, err := Load(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	if again.Check(Signups) == nil {
		t.Fatal("restart forgot the switch")
	}
	states, err := again.States(ctx)
	if err != nil || len(states) != len(All) || !states[0].Off || states[0].ChangedAt == nil || states[1].Off {
		t.Fatalf("states %+v, %v", states, err)
	}

	if err := again.Set(ctx, Signups, false, 0); err != nil || again.Check(Signups) != nil {
		t.Fatalf("turning back on: %v", err)
	}
}

func TestNilBoardNeverPauses(t *testing.T) {
	var b *Board
	if b.Check(Photos) != nil {
		t.Fatal("nil board paused")
	}
}

func TestParse(t *testing.T) {
	if n, err := Parse("photos"); err != nil || n != Photos {
		t.Fatal(n, err)
	}
	if _, err := Parse("everything"); !errors.Is(err, ErrUnknown) {
		t.Fatal(err)
	}
}
