package chat

import (
	"bytes"
	"runtime"
	"strings"
	"testing"
	"time"

	gws "github.com/gorilla/websocket"
)

// newRingHarness is newHarness with the shared sender on io_uring. It
// skips where io_uring does not exist. DRIFT_TEST_SEND=ring (or writes)
// puts the whole hub suite on the shared sender.
func newRingHarness(t *testing.T) *harness {
	t.Setenv("DRIFT_TEST_SEND", "ring")
	h := newHarness(t)
	if h.hub.sender == nil {
		t.Skip("io_uring is not available here")
	}
	return h
}

// TestRingFramesDecode checks the shared sender with Drift's settings and a
// real client that negotiated compression: a hello big enough to be deflated,
// then lines that arrive together and go out as one message.
func TestRingFramesDecode(t *testing.T) {
	h := newRingHarness(t)
	// 28 cards with an "about" line are about 100 bytes each, so the people
	// list passes compressFrom (2 KB) and is deflated; 29 sign-ups stay
	// under the 30 per network.
	const crowd = 28
	// Kept reachable: Go closes a socket nobody references when it is
	// garbage collected.
	people := make([]*peer, 0, crowd)
	for i := range crowd {
		people = append(people, h.joinAbout("crowd"+string(rune('a'+i)), "here for the late-night talk, music and the odd long walk"))
	}
	defer runtime.KeepAlive(people)

	asha := h.join("asha")
	dialer := gws.Dialer{EnableCompression: true}
	conn, _, err := dialer.Dial(h.wsURL+asha.token, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	// The people list comes first, as its own message (people.go), then
	// hello.
	_, list, err := conn.ReadMessage()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(list, []byte(`{"type":"people"`)) || bytes.Count(list, []byte(`"crowd`)) != crowd || len(list) < compressFrom {
		t.Fatalf("people (%d bytes) did not decode whole: %.200q", len(list), list)
	}
	if _, hello, err := conn.ReadMessage(); err != nil || !bytes.HasPrefix(hello, []byte(`{"type":"hello"`)) {
		t.Fatalf("hello: %.100q, %v", hello, err)
	}

	if err := conn.WriteJSON(map[string]any{"type": "join", "room_id": 1}); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"one", "two", "three"} {
		if err := conn.WriteJSON(map[string]any{"type": "chat", "room_id": 1, "content": s}); err != nil {
			t.Fatal(err)
		}
	}
	var seen []string
	for len(seen) < 3 {
		_, msg, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("after %v: %v", seen, err)
		}
		for line := range bytes.SplitSeq(msg, []byte("\n")) {
			if f, err := decodeFrame(line); err == nil && f["type"] == "chat" {
				seen = append(seen, f["content"].(string))
			}
		}
	}
	if strings.Join(seen, ",") != "one,two,three" {
		t.Fatalf("lines arrived as %v", seen)
	}

	h.hub.Kick(asha.id, "kicked", "bye", time.Time{})
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			if !gws.IsCloseError(err, gws.CloseNoStatusReceived) && !strings.Contains(err.Error(), "EOF") {
				t.Logf("closed with %v", err)
			}
			break
		}
	}
}
