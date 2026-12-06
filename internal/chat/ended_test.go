package chat

import (
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/user"
)

// endChat opens a chat between a and b, then drops a until their grace
// period ends, and returns b's door_closed.
func endChat(h *harness, a, b *peer) map[string]any {
	a.t.Helper()
	openDoor(a, b)
	h.drop(a)
	return b.expect("door_closed")
}

// letterTo is hello's letter_to as id to entry.
func letterTo(hello map[string]any) map[uint64]map[string]any {
	out := map[uint64]map[string]any{}
	list, _ := hello["letter_to"].([]any)
	for _, v := range list {
		e := v.(map[string]any)
		out[uint64(e["id"].(float64))] = e
	}
	return out
}

func TestLetterFollowsAChatThatEnded(t *testing.T) {
	h := newHarnessWithGrace(t, 20*time.Millisecond)
	asha := h.joinMember("asha", user.Settings{})
	ravi := h.joinMember("ravi", user.Settings{})

	closed := endChat(h, asha, ravi)
	until := int64(closed["letter_until"].(float64))
	if want := time.Now().Add(letterWindow).Unix(); until < want-5 || until > want+5 {
		t.Fatalf("letter_until = %d, want about %d", until, want)
	}
	// Asha is offline now, and the letter still goes.
	ravi.send(map[string]any{"type": "letter", "to": asha.id, "content": "it was lovely talking"})
	ravi.expect("letter_sent")
	ravi.send(map[string]any{"type": "letter", "to": asha.id, "content": "and again"})
	ravi.expectError("CONFLICT") // still one waiting letter per person

	if e := letterTo(ravi.reconnect())[asha.id]; e == nil || e["name"] != "asha" || int64(e["until"].(float64)) != until {
		t.Fatalf("ravi's hello letter_to = %v", e)
	}
	// Asha comes back: she may write to ravi too, with no chat open.
	if e := letterTo(asha.reconnect())[ravi.id]; e == nil || e["name"] != "ravi" {
		t.Fatalf("asha's hello letter_to = %v", e)
	}
	asha.send(map[string]any{"type": "letter", "to": ravi.id, "content": "likewise"})
	asha.expect("letter_sent")
}

func TestNoLetterAfterAChatWithAGuest(t *testing.T) {
	h := newHarnessWithGrace(t, 20*time.Millisecond)
	asha := h.joinMember("asha", user.Settings{})
	guest := h.join("guest")

	if closed := endChat(h, guest, asha); closed["letter_until"] != nil {
		t.Fatalf("a guest cannot get letters: %v", closed)
	}
	asha.send(map[string]any{"type": "letter", "to": guest.id, "content": "dear guest"})
	asha.expectError("FORBIDDEN")
	if got := letterTo(asha.reconnect()); len(got) != 0 {
		t.Fatalf("letter_to = %v; want none", got)
	}
}

func TestNoLetterAfterAKnockNobodyAnswered(t *testing.T) {
	h := newHarnessWithGrace(t, 20*time.Millisecond)
	asha := h.joinMember("asha", user.Settings{})
	ravi := h.joinMember("ravi", user.Settings{})
	ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "hi"})
	asha.expect("dm")
	ravi.expect("dm")
	h.drop(asha)
	if closed := ravi.expect("door_closed"); closed["letter_until"] != nil {
		t.Fatalf("the door never opened: %v", closed)
	}
	ravi.send(map[string]any{"type": "letter", "to": asha.id, "content": "dear asha"})
	ravi.expectError("FORBIDDEN")
}

func TestBlockEndsTheChanceOfALetter(t *testing.T) {
	h := newHarnessWithGrace(t, 20*time.Millisecond)
	asha := h.joinMember("asha", user.Settings{})
	ravi := h.joinMember("ravi", user.Settings{})
	endChat(h, asha, ravi)

	ravi.send(map[string]any{"type": "block", "user_id": asha.id})
	ravi.expect("presence") // the block's leave
	ravi.send(map[string]any{"type": "letter", "to": asha.id, "content": "dear asha"})
	ravi.expectError("FORBIDDEN")
	if got := letterTo(asha.reconnect()); len(got) != 0 {
		t.Fatalf("letter_to after a block = %v; want none", got)
	}
}

func TestEndedChatsExpireAndStayBounded(t *testing.T) {
	now := time.Now()
	var list []endedChat
	for i := range maxEndedPerPerson + 5 {
		list = withEnded(list, endedChat{with: uint64(i + 1), until: now.Add(time.Hour)}, now)
	}
	if len(list) != maxEndedPerPerson || list[0].with != 6 {
		t.Fatalf("len %d, oldest %d; want %d, the oldest five cut", len(list), list[0].with, maxEndedPerPerson)
	}
	list = withEnded(list, endedChat{with: 6, until: now.Add(2 * time.Hour)}, now)
	if len(list) != maxEndedPerPerson || list[len(list)-1].with != 6 || list[0].with != 7 {
		t.Fatal("a second note about the same person replaces the first")
	}
	if got := withEnded(list, endedChat{with: 999, until: now.Add(48 * time.Hour)}, now.Add(3*time.Hour)); len(got) != 1 {
		t.Fatalf("expired notes kept: %d", len(got))
	}

	h := newHarness(t)
	h.hub.mu.Lock()
	h.hub.ended[1] = []endedChat{{with: 2, until: now.Add(-time.Second)}}
	h.hub.ended[3] = []endedChat{{with: 4, until: now.Add(-time.Second)}, {with: 5, until: now.Add(time.Hour)}}
	h.hub.mu.Unlock()
	h.hub.pruneEnded(now)
	h.hub.mu.RLock()
	defer h.hub.mu.RUnlock()
	if _, ok := h.hub.ended[1]; ok || len(h.hub.ended[3]) != 1 || h.hub.ended[3][0].with != 5 {
		t.Fatalf("after the sweep: %v", h.hub.ended)
	}
}

func TestExpiredEndedChatAllowsNoLetter(t *testing.T) {
	h := newHarness(t)
	asha := h.joinMember("asha", user.Settings{})
	ravi := h.joinMember("ravi", user.Settings{})
	h.hub.mu.Lock()
	h.hub.ended[ravi.id] = []endedChat{{with: asha.id, name: "asha", until: time.Now().Add(-time.Second)}}
	h.hub.mu.Unlock()
	ravi.send(map[string]any{"type": "letter", "to": asha.id, "content": "too late"})
	ravi.expectError("FORBIDDEN")
	if got := letterTo(ravi.reconnect()); len(got) != 0 {
		t.Fatalf("letter_to = %v; an expired note is not listed", got)
	}
}
