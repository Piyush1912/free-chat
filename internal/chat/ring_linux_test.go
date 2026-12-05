package chat

import (
	"bytes"
	"net"
	"strings"
	"testing"
	"time"

	gws "github.com/gorilla/websocket"
)

// TestRingShutdownSendsClose checks Hub.Close sends every socket a close
// frame before the ring stops, so clients see a clean close, not a drop.
func TestRingShutdownSendsClose(t *testing.T) {
	h := newRingHarness(t)
	p := h.join("asha")
	h.hub.Close()
	_ = p.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	for {
		_, _, err := p.conn.ReadMessage()
		if err == nil {
			continue
		}
		if !gws.IsCloseError(err, gws.CloseNoStatusReceived, gws.CloseNormalClosure) {
			t.Fatalf("shutdown ended the socket with %v, want a close frame", err)
		}
		return
	}
}

// TestRingBacklogStaysInOrder shrinks one listener's socket buffers so the
// kernel takes only part of each send, then checks every line still
// arrives, whole and in order, once the listener reads: short sends,
// EAGAIN, and the backlog sent from its own buffer.
func TestRingBacklogStaysInOrder(t *testing.T) {
	h := newRingHarness(t)
	a, b, slow := h.join("talker1"), h.join("talker2"), h.join("slow")
	joinRoom(a, b, slow)

	h.hub.mu.RLock()
	c := h.hub.clients[slow.id]
	h.hub.mu.RUnlock()
	if err := c.conn.UnderlyingConn().(*net.TCPConn).SetWriteBuffer(4096); err != nil {
		t.Fatal(err)
	}
	if err := slow.conn.UnderlyingConn().(*net.TCPConn).SetReadBuffer(1024); err != nil {
		t.Fatal(err)
	}

	// The test filter keeps lines to 100 characters, shortens repeated
	// letters and phrases, and hides number runs that look like phone
	// numbers, so each line is unique letters-only words.
	const lines = 80
	word := func(n int) string {
		var w []byte
		for ; n > 0 || len(w) < 3; n /= 26 {
			w = append(w, byte('a'+n%26))
		}
		return string(w)
	}
	line := func(i int) string {
		var w strings.Builder
		w.WriteString(word(i))
		for k := 1; w.Len() < 90; k++ {
			w.WriteString(" " + word(i*997+k*7919))
		}
		return w.String()
	}
	for i := range lines {
		talker := a
		if i%2 == 1 {
			talker = b
		}
		talker.send(map[string]any{"type": "chat", "room_id": 1, "content": line(i)})
		for {
			if got := talker.expect("chat"); got["content"] == line(i) {
				break // its own echo, not the other talker's line
			} else if got["sender_id"] == float64(talker.id) {
				t.Fatalf("line %d was changed by the filter: %q", i, got["content"])
			}
		}
	}

	next := 0
	_ = slow.conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	for next < lines {
		_, msg, err := slow.conn.ReadMessage()
		if err != nil {
			t.Fatalf("after %d lines: %v", next, err)
		}
		for got := range bytes.SplitSeq(msg, []byte("\n")) {
			if !bytes.HasPrefix(got, []byte(`["c",`)) { // a room line (roomLineFrame)
				continue
			}
			if want := `"` + line(next) + `"`; !bytes.Contains(got, []byte(want)) {
				t.Fatalf("line %d came out wrong or out of order: %.160q", next, got)
			}
			next++
		}
	}
	if h.hub.sender.Stats().Backlogs == 0 {
		t.Fatal("the kernel took every send whole; the test did not exercise the backlog")
	}
}
