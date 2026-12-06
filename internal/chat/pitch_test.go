package chat

import (
	"strings"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/karma"
)

const pitch = "Hi! I sell private photo sets, cheap prices, message me on my other account"

func TestPitchSpread(t *testing.T) {
	log := &karmaLog{}
	h := &Hub{}
	h.Karma = log
	c := &Client{uid: 1}
	for person := uint64(10); person < 10+pitchFlag-1; person++ {
		if h.isPitchSpam(c, pitch, destination{user: person}) {
			t.Fatal("muted before the flag")
		}
	}
	if len(log.events) != 0 {
		t.Fatalf("karma before %d people: %v", pitchFlag, log.events)
	}
	h.isPitchSpam(c, pitch, destination{user: 100})
	h.isPitchSpam(c, pitch, destination{user: 101})
	if len(log.events) != 1 || log.events[0] != "1:"+string(karma.PitchSpread) {
		t.Fatalf("karma after %d people: %v; charged once per spell", pitchFlag+1, log.events)
	}
	muted := false
	for person := uint64(200); person < 200+pitchMute; person++ {
		muted = h.isPitchSpam(c, pitch, destination{user: person}) || muted
	}
	if !muted {
		t.Fatalf("not muted after %d people", pitchMute)
	}
}

func TestPitchSpreadLeavesNormalPeopleAlone(t *testing.T) {
	h := &Hub{}
	c := &Client{uid: 1}
	for person := uint64(1); person <= 20; person++ {
		if h.isPitchSpam(c, "hey there", destination{user: person}) {
			t.Fatal("a short greeting to many people was muted")
		}
	}
	for range 20 {
		if h.isPitchSpam(c, pitch, destination{user: 7}) {
			t.Fatal("one conversation counted as many people (repeatRun handles that)")
		}
	}
	if h.isPitchSpam(c, pitch, destination{room: 1}) {
		t.Fatal("a room line counted")
	}
}

func TestPitchWindowForgets(t *testing.T) {
	var r pitchRun
	now := time.Unix(1_800_000_000, 0)
	shape := lineHash(destination{}, lineShape(strings.Repeat("x", 40)))
	r, _ = r.next(shape, 1, now)
	r, n := r.next(shape, 2, now.Add(pitchWindow+time.Second))
	if n != 1 || len(r.sends) != 1 {
		t.Fatalf("people %d, kept %d; the old send should be forgotten", n, len(r.sends))
	}
}
