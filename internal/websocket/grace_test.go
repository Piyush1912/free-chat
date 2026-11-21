package websocket

import (
	"runtime"
	"testing"
	"time"
)

// drop closes p's socket, as a reload or a lost connection does, and
// waits until the hub has seen it go.
func (h *harness) drop(p *peer) {
	p.t.Helper()
	if err := p.conn.Close(); err != nil {
		p.t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		h.hub.mu.RLock()
		_, online := h.hub.clients[p.id]
		h.hub.mu.RUnlock()
		if !online {
			return
		}
		if time.Now().After(deadline) {
			p.t.Fatalf("user %d still online after their socket closed", p.id)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// awayCount is how many people the hub is holding chats for.
func (h *harness) awayCount() int {
	h.hub.mu.RLock()
	defer h.hub.mu.RUnlock()
	return len(h.hub.absent)
}

func TestReconnectInGraceKeepsDoorsKnockAndLadder(t *testing.T) {
	h := newHarnessWithGrace(t, time.Minute)
	asha, ravi, nia := h.join("asha"), h.join("ravi"), h.join("nia")
	openDoor(asha, ravi)
	asha.send(map[string]any{"type": "closer", "user_id": ravi.id})
	asha.expect("closer")
	ravi.expect("closer")
	nia.send(map[string]any{"type": "dm", "to": asha.id, "content": "knock from nia"})
	asha.expect("dm")
	nia.expect("dm")

	h.drop(asha)
	if ev := ravi.expect("presence"); ev["event"] != "leave" {
		t.Fatalf("the room list must show her gone: %v", ev)
	}
	// While she is away, her chats wait, and her peers are told why their
	// messages do not go through.
	ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "still there?"})
	if e := ravi.expect("error"); e["error"] != errAway.Msg {
		t.Fatalf("message to someone away: %v", e)
	}
	ravi.send(map[string]any{"type": "tomorrow", "user_id": asha.id})
	if e := ravi.expect("error"); e["error"] != errAway.Msg {
		t.Fatalf("tomorrow to someone away: %v", e)
	}
	// Ravi reloads too: his hello still has the chat, with her card.
	doors := ravi.reconnect()["doors"].([]any)
	if len(doors) != 1 {
		t.Fatalf("ravi's doors while she is away = %v", doors)
	}
	if d := doors[0].(map[string]any); d["away"] != true || d["card"] == nil || d["open"] != true {
		t.Fatalf("an away peer's door: %v", d)
	}

	hello := asha.reconnect()
	if h.awayCount() != 0 {
		t.Fatalf("coming back must end the grace period")
	}
	byPeer := map[uint64]map[string]any{}
	for _, d := range hello["doors"].([]any) {
		v := d.(map[string]any)
		byPeer[uint64(v["with"].(float64))] = v
	}
	if d := byPeer[ravi.id]; d == nil || d["open"] != true || d["asked_by_me"] != true || d["away"] != nil {
		t.Fatalf("open chat and ladder after reconnect: %v", d)
	}
	if d := byPeer[nia.id]; d == nil || d["open"] != false || d["knock"] == nil {
		t.Fatalf("waiting knock after reconnect: %v", d)
	}
	// Both sides go on as before.
	ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "welcome back"})
	if got := asha.expect("dm"); got["content"] != "welcome back" {
		t.Fatalf("dm after reconnect: %v", got)
	}
}

func TestGraceExpiryEndsDoorsAndDeclines(t *testing.T) {
	h := newHarnessWithGrace(t, 200*time.Millisecond)
	asha, ravi, nia := h.join("asha"), h.join("ravi"), h.join("nia")
	openDoor(asha, ravi)
	nia.send(map[string]any{"type": "dm", "to": asha.id, "content": "knock"})
	asha.expect("dm")
	asha.send(map[string]any{"type": "decline", "user_id": nia.id})
	nia.expect("door_closed")

	h.drop(asha)
	ev := ravi.expect("door_closed")
	if ev["reason"] != "left" || uint64(ev["with"].(float64)) != asha.id {
		t.Fatalf("door_closed after grace = %v", ev)
	}
	if h.awayCount() != 0 {
		t.Fatalf("an ended grace period must be forgotten")
	}
	if doors := asha.reconnect()["doors"].([]any); len(doors) != 0 {
		t.Fatalf("doors after grace = %v", doors)
	}
	// The decline ended with her chats, as it did when she left at once.
	nia.send(map[string]any{"type": "dm", "to": asha.id, "content": "try again"})
	if got := asha.expect("dm"); got["knock"] != true {
		t.Fatalf("knock after the decline ended: %v", got)
	}
}

func TestPeerSeesNoDoorClosedDuringGrace(t *testing.T) {
	h := newHarnessWithGrace(t, time.Minute)
	asha, ravi := h.join("asha"), h.join("ravi")
	openDoor(asha, ravi)
	h.drop(asha)
	asha.reconnect()
	// Ravi's frames from her leave to now: a leave and a join, no door_closed.
	ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "marker"})
	for {
		f := ravi.next("the marker dm")
		switch f["type"] {
		case "door_closed":
			t.Fatalf("peer saw the chat end during grace: %v", f)
		case "dm":
			if f["content"] != "marker" {
				continue
			}
			if f["knock"] == true {
				t.Fatalf("the open chat ended during grace: %v", f)
			}
			return
		}
	}
}

func TestDeclineSurvivesAReload(t *testing.T) {
	h := newHarnessWithGrace(t, time.Minute)
	asha, ravi := h.join("asha"), h.join("ravi")
	ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "hi"})
	asha.expect("dm")
	asha.send(map[string]any{"type": "decline", "user_id": ravi.id})
	ravi.expect("door_closed")

	h.drop(ravi)
	ravi.reconnect()
	ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "hi again"})
	if e := ravi.expect("error"); e["error"] != errDeclined.Msg {
		t.Fatalf("a reload must not undo a decline: %v", e)
	}
}

func TestRepeatRunSurvivesAReload(t *testing.T) {
	h := newHarnessWithGrace(t, time.Minute)
	ravi := h.join("ravi")
	joinRoom(ravi)
	for range repeatLimit {
		ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": "buy now"})
		ravi.expect("chat")
	}
	h.drop(ravi)
	ravi.reconnect()
	joinRoom(ravi)
	ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": "buy now"})
	if n := ravi.expect("notice"); n["code"] != "muted" {
		t.Fatalf("a reload must not reset the repeat count: %v", n)
	}
}

// Each grace period is a timer, not a goroutine: neither waiting, nor
// coming back, nor running out may leave one behind.
func TestGracePeriodsLeakNoGoroutines(t *testing.T) {
	h := newHarnessWithGrace(t, 50*time.Millisecond)
	asha, ravi := h.join("asha"), h.join("ravi")
	openDoor(asha, ravi)
	before := runtime.NumGoroutine()
	for range 20 {
		h.drop(asha)
		asha.reconnect()
	}
	h.drop(asha)
	ravi.expect("door_closed")
	asha.reconnect()

	deadline := time.Now().Add(3 * time.Second)
	for runtime.NumGoroutine() > before {
		if time.Now().After(deadline) {
			t.Fatalf("goroutines: %d before, %d after", before, runtime.NumGoroutine())
		}
		time.Sleep(10 * time.Millisecond)
	}
	if h.awayCount() != 0 {
		t.Fatalf("grace periods left: %d", h.awayCount())
	}
}

// Closing the hub stops every waiting grace period, so shutdown leaves no
// timer to fire into a stopped hub.
func TestCloseStopsGracePeriods(t *testing.T) {
	h := newHarnessWithGrace(t, time.Hour)
	asha, ravi := h.join("asha"), h.join("ravi")
	openDoor(asha, ravi)
	h.drop(asha)
	if h.awayCount() != 1 {
		t.Fatalf("away = %d, want 1", h.awayCount())
	}
	h.hub.Close()
	if h.awayCount() != 0 {
		t.Fatalf("Close left %d grace periods", h.awayCount())
	}
}
