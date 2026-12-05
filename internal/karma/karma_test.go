package karma

import (
	"context"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/database"
	"github.com/v3danth/free-chat/internal/database/dbtest"
)

// add stores n events of e for user, at.
func add(t *testing.T, s *Store, user uint64, e Event, n int, at time.Time) {
	t.Helper()
	rs := make([]record, n)
	for i := range rs {
		rs[i] = record{user: user, event: e, at: at}
	}
	if err := s.insert(context.Background(), rs); err != nil {
		t.Fatal(err)
	}
}

func scoreFor(t *testing.T, s *Store, user uint64) Score {
	t.Helper()
	got, err := s.Scores(context.Background(), []uint64{user})
	if err != nil {
		t.Fatal(err)
	}
	return got[user]
}

func TestScoreCapsEachDay(t *testing.T) {
	db := dbtest.Open(t)
	s := NewStore(db)
	ravi := dbtest.Guest(t, db, "ravi", time.Hour)
	now := time.Now()
	add(t, s, ravi, TimeOnline, 50, now)                   // farmed: counts DailyCap times
	add(t, s, ravi, TimeOnline, 5, now.Add(-24*time.Hour)) // another day: its own cap
	add(t, s, ravi, SpamMuted, 1, now)
	want := Rules[TimeOnline].Points*(Rules[TimeOnline].DailyCap+5) + Rules[SpamMuted].Points
	sc := scoreFor(t, s, ravi)
	if sc.Points != want {
		t.Fatalf("points = %d, want %d (%+v)", sc.Points, want, sc.Reasons)
	}
	if sc.Reasons[0].Event != SpamMuted && sc.Reasons[0].Event != TimeOnline {
		t.Errorf("reasons not by effect: %+v", sc.Reasons)
	}
}

func TestOldEventsFade(t *testing.T) {
	db := dbtest.Open(t)
	s := NewStore(db)
	ravi := dbtest.Guest(t, db, "ravi", time.Hour)
	add(t, s, ravi, Banned, 1, time.Now().Add(-Window-time.Hour))
	if sc := scoreFor(t, s, ravi); sc.Points != 0 || sc.Band != BandNormal {
		t.Fatalf("an event past the window still counts: %+v", sc)
	}
	if err := s.Purge(context.Background()); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM karma_events`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("after purge: %d events, %v", n, err)
	}
}

// Points are not stored: changing a rule changes scores already earned.
func TestRulesApplyToPastEvents(t *testing.T) {
	db := dbtest.Open(t)
	s := NewStore(db)
	ravi := dbtest.Guest(t, db, "ravi", time.Hour)
	add(t, s, ravi, PhotoSet, 1, time.Now())
	saved := Rules[PhotoSet]
	t.Cleanup(func() { Rules[PhotoSet] = saved })
	Rules[PhotoSet] = Rule{Points: 40, DailyCap: 1, Why: "photo"}
	if sc := scoreFor(t, s, ravi); sc.Points != 40 {
		t.Fatalf("points = %d after the rule changed to 40", sc.Points)
	}
}

func TestBands(t *testing.T) {
	for _, tc := range []struct {
		score int
		want  Band
	}{{-100, BandLow}, {-20, BandLow}, {0, BandNormal}, {49, BandNormal}, {50, BandTrusted}} {
		if got := BandOf(tc.score); got != tc.want {
			t.Errorf("BandOf(%d) = %s, want %s", tc.score, got, tc.want)
		}
	}
}

// The recorder writes what it was given, in batches, and never blocks a
// caller, even with nobody draining it.
func TestRecorder(t *testing.T) {
	db := dbtest.Open(t)
	s := NewStore(db)
	ravi := dbtest.Guest(t, db, "ravi", time.Hour)
	r := NewRecorder(s)
	for range recorderQueue + 10 { // more than fit: the rest are dropped
		r.Add(ravi, ImageShared)
	}
	if r.dropped.Load() != 10 {
		t.Fatalf("dropped %d, want 10", r.dropped.Load())
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { r.Run(ctx); close(done) }()
	cancel()
	<-done
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM karma_events WHERE user_id = ? AND at > ?`, ravi, database.Time(time.Now().Add(-time.Minute))).Scan(&n); err != nil || n != recorderQueue {
		t.Fatalf("stored %d, want %d: %v", n, recorderQueue, err)
	}
	var nobody *Recorder
	nobody.Add(ravi, Banned) // a nil recorder records nothing, without a panic
}

// "Someone blocked them" counts people, not blocks: one person blocking
// again and again, or blocking, unblocking and blocking, counts once.
func TestDistinctRuleCountsPeople(t *testing.T) {
	db := dbtest.Open(t)
	s := NewStore(db)
	victim := dbtest.Guest(t, db, "victim", time.Hour)
	now := time.Now()
	var rs []record
	for range 10 { // one attacker, ten blocks
		rs = append(rs, record{user: victim, event: BlockedBy, at: now, actor: 900})
	}
	if err := s.insert(context.Background(), rs); err != nil {
		t.Fatal(err)
	}
	if got := scoreFor(t, s, victim).Points; got != Rules[BlockedBy].Points {
		t.Fatalf("one person blocking ten times = %d, want %d", got, Rules[BlockedBy].Points)
	}
	rs = []record{{user: victim, event: BlockedBy, at: now, actor: 901}, {user: victim, event: BlockedBy, at: now.Add(-48 * time.Hour), actor: 902}}
	if err := s.insert(context.Background(), rs); err != nil {
		t.Fatal(err)
	}
	if got := scoreFor(t, s, victim).Points; got != 3*Rules[BlockedBy].Points {
		t.Fatalf("three people = %d, want %d", got, 3*Rules[BlockedBy].Points)
	}
}
