package chat

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/v3danth/free-chat/internal/rooms"
)

func TestRoomChoices(t *testing.T) {
	own := []uint64{5, 6}
	var rc roomChoice
	if got := rc.roomsFor(own); !slices.Equal(got, []uint64{rooms.Main, 5, 6}) {
		t.Fatalf("no choices: %v", got)
	}
	rc = rc.withLeave(5).withJoin(9)
	if got := rc.roomsFor(own); !slices.Equal(got, []uint64{rooms.Main, 6, 9}) {
		t.Fatalf("left 5, joined 9: %v", got)
	}
	rc = rc.withJoin(5).withLeave(9)
	if got := rc.roomsFor(own); !slices.Equal(got, []uint64{rooms.Main, 5, 6}) {
		t.Fatalf("undone: %v", got)
	}
	if got := (roomChoice{}).withLeave(rooms.Main).roomsFor(nil); !slices.Equal(got, []uint64{rooms.Main}) {
		t.Fatalf("the main room was left: %v", got)
	}
}

// A choice is copied, never shared: an older value must not change when
// a newer one is made from it.
func TestRoomChoiceIsAValue(t *testing.T) {
	a := roomChoice{}.withJoin(1)
	b := a.withJoin(2)
	c := a.withJoin(3)
	if !slices.Equal(b.joined, []uint64{1, 2}) || !slices.Equal(c.joined, []uint64{1, 3}) {
		t.Fatalf("b %v c %v", b.joined, c.joined)
	}
}

type fakeChoices struct {
	left, joined []uint64
	reads        int
	saved        []string
}

func (f *fakeChoices) Choices(context.Context, uint64) ([]uint64, []uint64, error) {
	f.reads++
	return f.left, f.joined, nil
}

func (f *fakeChoices) Save(_ context.Context, uid, rid uint64, joined bool) error {
	f.saved = append(f.saved, fmt.Sprint(uid, rid, joined))
	return nil
}

// After a restart memory is empty: the saved choices load once, on connect.
func TestSavedChoicesLoadOnce(t *testing.T) {
	store := &fakeChoices{left: []uint64{5}, joined: []uint64{9}}
	h := &Hub{choices: make(map[uint64]roomChoice), rooms: map[uint64]*room{rooms.Main: {}, 5: {}, 6: {}, 9: {}}}
	h.Choices = store
	h.loadChoices(context.Background(), 42)
	h.loadChoices(context.Background(), 42)
	if store.reads != 1 {
		t.Fatalf("read the store %d times, want once", store.reads)
	}
	c := &Client{uid: 42, places: []uint64{5, 6}}
	if got := h.startRoomsLocked(c); !slices.Equal(got, []uint64{rooms.Main, 6, 9}) {
		t.Fatalf("start rooms %v", got)
	}
	h.saveChoice(42, 6, false)
	h.saveChoice(42, rooms.Main, false)
	if len(store.saved) != 1 || store.saved[0] != "42 6 false" {
		t.Fatalf("saved %v; the main room is never saved", store.saved)
	}
}
