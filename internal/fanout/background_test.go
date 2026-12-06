package fanout

import (
	"strings"
	"testing"
	"time"
)

// A background connection gets the lines that came while it rested in
// one later write, in order and with none lost; a foreground one keeps
// getting them every window; coming back to the foreground flushes at once.
func TestBackgroundConnectionRestsThenGetsEverything(t *testing.T) {
	forEachMode(t, func(t *testing.T, mode Mode) {
		srv := newServer(t, Options{
			Mode: mode, Separator: []byte("\n"),
			Window:          func() time.Duration { return 10 * time.Millisecond },
			BackgroundEvery: 400 * time.Millisecond,
		})
		room := srv.s.NewTopic()
		wsFront, front := srv.dial(t, false)
		wsBack, back := srv.dial(t, false)
		room.Subscribe(front)
		room.Subscribe(back)
		room.Publish([]byte("zero"), nil)
		readLines(t, wsFront, 1)
		readLines(t, wsBack, 1) // the first send sets lastSend
		back.SetBackground(true)
		rested := time.Now()

		for _, l := range []string{"one", "two", "three"} {
			room.Publish([]byte(l), nil)
			readLines(t, wsFront, 1) // the foreground gets each at once
			time.Sleep(30 * time.Millisecond)
		}
		// One write after the rest, holding all three: gorilla cannot read
		// again after a timed-out read, so arrival time stands in for
		// "nothing came early".
		got := strings.Split(string(read(t, wsBack)), "\n")
		if strings.Join(got, ",") != "one,two,three" {
			t.Fatalf("after its rest the background connection got %q in one write", got)
		}
		if waited := time.Since(rested); waited < 300*time.Millisecond {
			t.Fatalf("the background connection was written to after %v, before its rest ended", waited)
		}

		room.Publish([]byte("four"), nil)
		readLines(t, wsFront, 1)
		start := time.Now()
		back.SetBackground(false)
		if got := strings.Join(readLines(t, wsBack, 1), ","); got != "four" {
			t.Fatalf("back in front it got %q", got)
		}
		if waited := time.Since(start); waited > 200*time.Millisecond {
			t.Fatalf("coming back to the front waited %v; it should flush at once", waited)
		}
	})
}

// Resting never makes a connection too slow: once its room logs reach
// half of MaxQueue, it is written to at once.
func TestBackgroundRestEndsBeforeTheQueueFills(t *testing.T) {
	srv := newServer(t, Options{
		Separator: []byte("\n"), MaxQueue: 8,
		Window:          func() time.Duration { return 5 * time.Millisecond },
		BackgroundEvery: time.Hour,
	})
	room := srv.s.NewTopic()
	ws, c := srv.dial(t, false)
	room.Subscribe(c)
	room.Publish([]byte("first"), nil)
	readLines(t, ws, 1)
	c.SetBackground(true)
	for i := range 6 {
		room.Publish([]byte{byte('a' + i)}, nil)
		time.Sleep(10 * time.Millisecond)
	}
	got := readLines(t, ws, 4) // 4 = MaxQueue/2 ends the rest
	if len(got) < 4 || got[0] != "a" {
		t.Fatalf("got %q, want the waiting lines from a", got)
	}
	if s := srv.s.Stats(); s.Drops != 0 {
		t.Fatalf("a resting connection was dropped: %+v", s)
	}
}
