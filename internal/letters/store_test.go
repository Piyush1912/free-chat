package letters

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/database/dbtest"
	"github.com/v3danth/free-chat/internal/id"
)

// TestStoreSQL checks one letter at a time per pair, and that a letter is
// due exactly when its time comes, compared as stored UTC text.
func TestStoreSQL(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	s := NewStore(db)
	ann, bo := dbtest.Guest(t, db, "ann", 0), dbtest.Guest(t, db, "bo", 0)
	ids := &id.Generator{}

	at := time.Now().Add(time.Hour)
	l := Letter{ID: ids.Next(), SenderID: ann, RecipientID: bo, SenderName: "ann", Body: "hello", DeliverAt: at}
	if err := s.Send(ctx, l); err != nil {
		t.Fatal(err)
	}
	l.ID = ids.Next()
	if err := s.Send(ctx, l); !errors.Is(err, ErrPending) {
		t.Fatalf("second letter on its way: %v", err)
	}
	if due, err := s.Due(ctx, time.Now(), []uint64{bo}, 10); err != nil || len(due) != 0 {
		t.Fatalf("due early: %v, %v", due, err)
	}
	due, err := s.Due(ctx, at.Add(time.Second), []uint64{bo}, 10)
	if err != nil || len(due) != 1 || due[0].Body != "hello" || !due[0].DeliverAt.Equal(at.Truncate(time.Second)) {
		t.Fatalf("due = %+v, %v", due, err)
	}
	if err := s.MarkDelivered(ctx, []uint64{due[0].ID}); err != nil {
		t.Fatal(err)
	}
	if due, _ := s.Due(ctx, at.Add(time.Second), []uint64{bo}, 10); len(due) != 0 {
		t.Fatalf("delivered letter still due: %v", due)
	}
}
