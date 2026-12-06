package rooms

import (
	"context"
	"slices"
	"testing"

	"github.com/v3danth/free-chat/internal/database/dbtest"
)

func TestChoicesSurviveARestart(t *testing.T) {
	db := dbtest.Open(t)
	ctx := context.Background()
	if _, err := db.Exec(`INSERT INTO users (id, kind, name, name_key, gender, age) VALUES (7, 'guest', 'ravi', 'ravi', 'male', 30)`); err != nil {
		t.Fatal(err)
	}
	rooms := NewStore(db)
	a, err := rooms.Open(ctx, "Night owls", 0)
	if err != nil {
		t.Fatal(err)
	}
	b, err := rooms.Open(ctx, "Cricket", 0)
	if err != nil {
		t.Fatal(err)
	}
	s := NewChoiceStore(db)
	_ = s.Save(ctx, 7, a.ID, false)
	_ = s.Save(ctx, 7, b.ID, true)
	_ = s.Save(ctx, 7, a.ID, true) // changed their mind
	_ = s.Save(ctx, 7, a.ID, false)

	left, joined, err := NewChoiceStore(db).Choices(ctx, 7)
	if err != nil || !slices.Equal(left, []uint64{a.ID}) || !slices.Equal(joined, []uint64{b.ID}) {
		t.Fatalf("left %v joined %v, %v", left, joined, err)
	}
	if _, err := db.Exec(`DELETE FROM users WHERE id = 7`); err != nil {
		t.Fatal(err)
	}
	if left, joined, _ := s.Choices(ctx, 7); len(left)+len(joined) != 0 {
		t.Fatal("choices outlived the account")
	}
}
