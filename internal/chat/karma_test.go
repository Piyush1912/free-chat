package chat

import (
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/karma"
)

// karmaLog is a KarmaRecorder that keeps what it was told.
type karmaLog struct {
	mu     sync.Mutex
	events []string // "user:event"
}

func (k *karmaLog) Add(user uint64, e karma.Event) { k.AddBy(user, e, 0) }

func (k *karmaLog) AddBy(user uint64, e karma.Event, _ uint64) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.events = append(k.events, fmt.Sprintf("%d:%s", user, e))
}

// count is how many times user's e was recorded.
func (k *karmaLog) count(user uint64, e karma.Event) int {
	k.mu.Lock()
	defer k.mu.Unlock()
	n := 0
	for _, ev := range k.events {
		if ev == fmt.Sprintf("%d:%s", user, e) {
			n++
		}
	}
	return n
}

// has reports whether user's e is recorded, waiting a moment for it: the
// hub records karma just after it sends the frames a test waits for.
func (k *karmaLog) has(user uint64, e karma.Event) bool {
	want := fmt.Sprintf("%d:%s", user, e)
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		k.mu.Lock()
		found := slices.Contains(k.events, want)
		k.mu.Unlock()
		if found {
			return true
		}
	}
	return false
}

// The hub records karma where things happen: a knock answered, getting
// closer, a long conversation, a block, a refused link and a spam mute.
func TestKarmaEventsAreRecorded(t *testing.T) {
	h := newHarness(t)
	log := &karmaLog{}
	h.hub.Karma = log
	asha, ravi := h.join("asha"), h.join("ravi")

	openDoor(asha, ravi)
	if !log.has(asha.id, karma.KnockAnswered) {
		t.Error("knock answered not recorded for the knocker")
	}

	for _, p := range []*peer{asha, ravi} {
		other := ravi
		if p == ravi {
			other = asha
		}
		p.send(map[string]any{"type": "closer", "user_id": other.id})
		asha.expect("closer")
		ravi.expect("closer")
	}
	if !log.has(asha.id, karma.GotCloser) || !log.has(ravi.id, karma.GotCloser) {
		t.Error("getting closer not recorded for both")
	}

	for i := range longChatLines {
		for _, p := range []*peer{asha, ravi} {
			other := ravi
			if p == ravi {
				other = asha
			}
			p.send(map[string]any{"type": "dm", "to": other.id, "content": fmt.Sprintf("line %s %d", string(rune('a'+i%26)), i)})
			asha.expect("dm")
			ravi.expect("dm")
		}
	}
	if !log.has(asha.id, karma.LongChat) || !log.has(ravi.id, karma.LongChat) {
		t.Error("long conversation not recorded for both")
	}

	joinRoom(ravi)
	ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": "see pics at hotpics.com"})
	ravi.expect("error")
	if !log.has(ravi.id, karma.LinkRefused) {
		t.Error("refused link not recorded")
	}

	asha.send(map[string]any{"type": "block", "user_id": ravi.id})
	ravi.expect("presence")
	if !log.has(ravi.id, karma.BlockedBy) {
		t.Error("being blocked not recorded")
	}
}

// Blocking someone already blocked records nothing new.
func TestRepeatBlockRecordsKarmaOnce(t *testing.T) {
	h := newHarness(t)
	log := &karmaLog{}
	h.hub.Karma = log
	asha, ravi := h.join("asha"), h.join("ravi")
	for range 5 {
		asha.send(map[string]any{"type": "block", "user_id": ravi.id})
	}
	asha.send(map[string]any{"type": "chat", "room_id": 99, "content": "after the blocks"}) // a barrier: the blocks ran first
	asha.expect("error")
	if !log.has(ravi.id, karma.BlockedBy) {
		t.Fatal("the first block was not recorded")
	}
	if n := log.count(ravi.id, karma.BlockedBy); n != 1 {
		t.Fatalf("recorded %d times for five blocks, want once", n)
	}
}
