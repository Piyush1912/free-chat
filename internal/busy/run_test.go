package busy

import (
	"context"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/database/dbtest"
)

// fakeLive counts a fixed crowd and keeps the last windows it was shown.
type fakeLive struct {
	counts  map[string]int
	windows map[string]Window
}

func (f *fakeLive) PlaceCounts() map[string]int { return f.counts }
func (f *fakeLive) SetBusy(w map[string]Window) { f.windows = w }

func TestSampleRecordsAndShowsReadyWindows(t *testing.T) {
	ctx := context.Background()
	store := NewStore(dbtest.Open(t))
	live := &fakeLive{counts: map[string]int{"GB/London": 4}}
	start := Slot(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	for slot := start; slot < start+7*hoursPerDay-1; slot++ {
		if err := Sample(ctx, store, live, slot); err != nil {
			t.Fatal(err)
		}
	}
	if len(live.windows) != 0 {
		t.Fatalf("one hour short of a week shows %v; want nothing", live.windows)
	}
	if err := Sample(ctx, store, live, start+7*hoursPerDay-1); err != nil {
		t.Fatal(err)
	}
	if _, ok := live.windows["GB/London"]; !ok {
		t.Fatalf("a full week shows %v; want London", live.windows)
	}
}

func TestSlotIsTheUTCHour(t *testing.T) {
	at := time.Date(2026, 12, 5, 17, 42, 0, 0, time.FixedZone("IST", 5*3600+1800))
	if got := Slot(at) % hoursPerDay; got != 12 {
		t.Fatalf("17:42 IST is hour %d UTC; want 12", got)
	}
}
