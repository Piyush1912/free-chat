package twostep

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/database/dbtest"
)

// codeNow is what the app would show for secret at now.
func codeNow(t *testing.T, secret string, now time.Time) string {
	t.Helper()
	key, err := encoding.DecodeString(secret)
	if err != nil {
		t.Fatal(err)
	}
	c := codeAt(key, step(now))
	b := []byte("000000")
	for i := 5; i >= 0; i-- {
		b[i] = byte('0' + c%10)
		c /= 10
	}
	return string(b)
}

func newTestService(t *testing.T) (*Service, uint64, *time.Time) {
	db := dbtest.Open(t)
	res, err := db.Exec(`INSERT INTO users (kind, role, name, name_key, gender, age, email, password_hash)
		VALUES ('member', 'moderator', 'mod', 'mod', 'other', 30, 'mod@example.com', 'x')`)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	now := time.Unix(1_800_000_000, 0)
	svc := NewService(db, "test-server-secret")
	svc.now = func() time.Time { return now }
	return svc, uint64(id), &now
}

func TestSetupFlow(t *testing.T) {
	svc, id, now := newTestService(t)
	ctx := context.Background()

	if err := svc.Check(ctx, id, "123456"); !errors.Is(err, ErrNotStarted) {
		t.Fatalf("check before setup: %v", err)
	}
	setup, err := svc.Start(ctx, id, "mod@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if on, _ := svc.IsOn(ctx, id); on {
		t.Fatal("on before the first code")
	}
	if err := svc.TurnOn(ctx, id, "000000"); !errors.Is(err, ErrWrongCode) {
		t.Fatalf("wrong code turned it on: %v", err)
	}
	code := codeNow(t, setup.Secret, *now)
	if err := svc.TurnOn(ctx, id, code); err != nil {
		t.Fatal(err)
	}
	if on, _ := svc.IsOn(ctx, id); !on {
		t.Fatal("not on after a good code")
	}
	if _, err := svc.Start(ctx, id, "x"); !errors.Is(err, ErrAlreadyOn) {
		t.Fatalf("restart while on: %v", err)
	}

	// The code that turned it on cannot sign in: each code works once.
	if err := svc.Check(ctx, id, code); !errors.Is(err, ErrWrongCode) {
		t.Fatalf("reused code: %v", err)
	}
	*now = now.Add(30 * time.Second)
	next := codeNow(t, setup.Secret, *now)
	if err := svc.Check(ctx, id, next); err != nil {
		t.Fatalf("next code: %v", err)
	}
	if err := svc.Check(ctx, id, next); !errors.Is(err, ErrWrongCode) {
		t.Fatalf("same code twice: %v", err)
	}

	if err := svc.Reset(ctx, id); err != nil {
		t.Fatal(err)
	}
	if on, _ := svc.IsOn(ctx, id); on {
		t.Fatal("still on after reset")
	}
}

// A setup never finished does not let codes sign in.
func TestUnfinishedSetupCannotSignIn(t *testing.T) {
	svc, id, now := newTestService(t)
	ctx := context.Background()
	setup, _ := svc.Start(ctx, id, "mod@example.com")
	if err := svc.Check(ctx, id, codeNow(t, setup.Secret, *now)); !errors.Is(err, ErrNotStarted) {
		t.Fatalf("check on unfinished setup: %v", err)
	}
}
