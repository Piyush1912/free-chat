package busy

import (
	"context"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/database/dbtest"
)

func TestRecordAddsOneSamplePerPlaceAndHour(t *testing.T) {
	ctx := context.Background()
	s := NewStore(dbtest.Open(t))
	const slot = 24*1000 + 20 // 20:00 UTC
	if err := s.Record(ctx, slot, map[string]int{"IN": 12, "IN/Mumbai": 5}); err != nil {
		t.Fatal(err)
	}
	// A restart in the same hour samples again: it must not count twice.
	if err := s.Record(ctx, slot, map[string]int{"IN": 40}); err != nil {
		t.Fatal(err)
	}
	// The next hour, Mumbai's room has closed: it still gets a sample, of zero.
	if err := s.Record(ctx, slot+1, map[string]int{"IN": 3}); err != nil {
		t.Fatal(err)
	}
	days, err := s.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	in, mumbai := days["IN"], days["IN/Mumbai"]
	if in.Samples[20] != 1 || in.People[20] != 12 || in.Samples[21] != 1 || in.People[21] != 3 {
		t.Fatalf("IN = %+v", in)
	}
	if mumbai.Samples[20] != 1 || mumbai.People[20] != 5 || mumbai.Samples[21] != 1 || mumbai.People[21] != 0 {
		t.Fatalf("Mumbai = %+v; an empty hour is a sample of zero", mumbai)
	}
}

func TestRecordedWeekGivesAWindowAfterARestart(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	start := Slot(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	for slot := start; slot < start+7*hoursPerDay; slot++ {
		n := 1
		if slot%hoursPerDay >= 20 {
			n = 9
		}
		if err := NewStore(db).Record(ctx, slot, map[string]int{"IN/Mumbai": n}); err != nil {
			t.Fatal(err)
		}
	}
	// A new store on the same database, as after a restart.
	days, err := NewStore(db).Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if w := Windows(days); w["IN/Mumbai"] != (Window{From: 20, To: 0}) {
		t.Fatalf("Windows = %v; want 20 to 0", w)
	}
}
