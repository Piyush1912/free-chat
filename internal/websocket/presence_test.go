package websocket

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/user"
)

func TestPresenceMerge(t *testing.T) {
	tests := []struct{ first, next, want string }{
		{"join", "update", "join"}, // listeners never heard of the join
		{"join", "leave", "leave"},
		{"update", "update", "update"},
		{"update", "leave", "leave"},
		{"leave", "join", "join"}, // a reconnect within the batch
	}
	for _, tt := range tests {
		got := presenceChange{event: tt.first}.merged(presenceChange{event: tt.next})
		if got.event != tt.want {
			t.Errorf("%s then %s = %s, want %s", tt.first, tt.next, got.event, tt.want)
		}
	}
}

// bareClient is a socketless client of uid who has blocked no one.
func bareClient(uid uint64) *Client {
	return newClient(user.User{ID: uid}, map[uint64]struct{}{}, nil, nil)
}

// batchHub is a hub with listeners online and batching on, without sockets.
func batchHub(t *testing.T, ids ...uint64) (*Hub, map[uint64]*Client) {
	t.Helper()
	h := NewHub(Deps{PresenceEvery: time.Hour}, nil, nil)
	clients := make(map[uint64]*Client, len(ids))
	for _, uid := range ids {
		c := bareClient(uid)
		h.clients[uid] = c
		clients[uid] = c
	}
	return h, clients
}

// queued returns the presence lines waiting for c, frame by frame.
func queued(t *testing.T, c *Client) [][]map[string]any {
	t.Helper()
	var out [][]map[string]any
	for {
		select {
		case frame := <-c.send:
			var lines []map[string]any
			for _, line := range strings.Split(string(frame), "\n") {
				var ev map[string]any
				if err := json.Unmarshal([]byte(line), &ev); err != nil {
					t.Fatalf("frame line %q: %v", line, err)
				}
				lines = append(lines, ev)
			}
			out = append(out, lines)
		default:
			return out
		}
	}
}

// eventsOf lists a frame's lines as "event:user".
func eventsOf(frame []map[string]any) []string {
	out := make([]string, 0, len(frame))
	for _, ev := range frame {
		out = append(out, fmt.Sprintf("%s:%d", ev["event"], uint64(ev["user_id"].(float64))))
	}
	return out
}

func TestFlushPresenceSendsOneFramePerListener(t *testing.T) {
	h, cs := batchHub(t, 1, 2)
	for _, uid := range []uint64{10, 11} {
		cs[uid] = bareClient(uid)
	}
	h.announce(cs[10], "join", json.RawMessage(`{"name":"old"}`))
	h.announce(cs[11], "join", json.RawMessage(`{}`))
	h.announce(cs[10], "update", json.RawMessage(`{"name":"new"}`))
	h.announce(cs[11], "leave", nil)
	if got := queued(t, cs[1]); len(got) != 0 {
		t.Fatalf("sent before the batch: %v", got)
	}

	h.flushPresence()
	for _, uid := range []uint64{1, 2} {
		frames := queued(t, cs[uid])
		if len(frames) != 1 {
			t.Fatalf("listener %d got %d frames, want 1", uid, len(frames))
		}
		if got, want := strings.Join(eventsOf(frames[0]), " "), "join:10 leave:11"; got != want {
			t.Errorf("listener %d heard %q, want %q", uid, got, want)
		}
		if name := frames[0][0]["user"].(map[string]any)["name"]; name != "new" {
			t.Errorf("join carries card %v, want the edited one", name)
		}
	}

	h.flushPresence()
	if got := queued(t, cs[1]); len(got) != 0 {
		t.Errorf("an empty batch sent %v", got)
	}
}

func TestFlushPresenceHidesBlockedPeople(t *testing.T) {
	h, cs := batchHub(t, 1, 2, 3)
	x := newClient(user.User{ID: 10}, map[uint64]struct{}{2: {}}, nil, nil) // x blocked 2
	y := bareClient(11)
	cs[3].blocked[11] = struct{}{} // 3 blocked y
	h.announce(x, "join", json.RawMessage(`{}`))
	h.announce(y, "join", json.RawMessage(`{}`))
	h.flushPresence()

	want := map[uint64]string{1: "join:10 join:11", 2: "join:11", 3: "join:10"}
	for uid, w := range want {
		frames := queued(t, cs[uid])
		if len(frames) != 1 {
			t.Fatalf("listener %d got %d frames, want 1", uid, len(frames))
		}
		if got := strings.Join(eventsOf(frames[0]), " "); got != w {
			t.Errorf("listener %d heard %q, want %q", uid, got, w)
		}
	}
}

func TestIntroduceSendsAWaitingJoinFirst(t *testing.T) {
	h, cs := batchHub(t, 1)
	x := bareClient(10)
	h.introduceLocked(x, cs[1])
	if got := queued(t, cs[1]); len(got) != 0 {
		t.Fatalf("introduced someone with no waiting join: %v", got)
	}

	h.announce(x, "join", json.RawMessage(`{}`))
	h.introduceLocked(x, cs[1])
	frames := queued(t, cs[1])
	if len(frames) != 1 || strings.Join(eventsOf(frames[0]), " ") != "join:10" {
		t.Fatalf("introduction = %v, want join:10", frames)
	}
}

// BenchmarkFlushPresence is one batch of 50 joins (a second of the soak
// test's ramp) sent to everyone online.
func BenchmarkFlushPresence(b *testing.B) {
	for _, online := range []int{1000, 5000} {
		b.Run(fmt.Sprintf("online=%d", online), func(b *testing.B) {
			h := NewHub(Deps{PresenceEvery: time.Hour}, nil, nil)
			for uid := range uint64(online) {
				h.clients[uid] = bareClient(uid)
			}
			joiners := make([]*Client, 50)
			for i := range joiners {
				joiners[i] = bareClient(uint64(online + i))
			}
			card := json.RawMessage(`{"id":1,"name":"night_owl","gender":"f","age":24,"tags":["music"]}`)
			b.ReportAllocs()
			for b.Loop() {
				for _, j := range joiners {
					h.announce(j, "join", card)
				}
				h.flushPresence()
				b.StopTimer()
				for _, c := range h.clients {
					for len(c.send) > 0 {
						<-c.send
					}
				}
				b.StartTimer()
			}
		})
	}
}
