package chat

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestBatchQueuedSendsALoneFrameAsItIs(t *testing.T) {
	queue := make(chan []byte, 4)
	first := []byte(`{"type":"chat"}`)
	msg, _, closed := batchQueued(nil, first, queue)
	if &msg[0] != &first[0] || closed {
		t.Fatal("a lone frame must go out untouched, without a copy")
	}
}

func TestBatchQueuedJoinsWaitingFramesOnePerLine(t *testing.T) {
	queue := make(chan []byte, 4)
	queue <- []byte(`{"n":2}`)
	queue <- []byte(`{"n":3}`)
	msg, scratch, closed := batchQueued(nil, []byte(`{"n":1}`), queue)
	if string(msg) != "{\"n\":1}\n{\"n\":2}\n{\"n\":3}" || closed || len(queue) != 0 {
		t.Fatalf("got %q closed=%v", msg, closed)
	}
	// The scratch buffer is reused, and a lone frame afterwards is not
	// mixed up with what it held.
	msg, _, _ = batchQueued(scratch, []byte(`{"n":4}`), queue)
	if string(msg) != `{"n":4}` {
		t.Fatalf("reuse: %q", msg)
	}
}

func TestBatchQueuedReportsAClosedQueue(t *testing.T) {
	queue := make(chan []byte, 2)
	queue <- []byte(`{"n":2}`)
	close(queue)
	msg, _, closed := batchQueued(nil, []byte(`{"n":1}`), queue)
	if !closed || string(msg) != "{\"n\":1}\n{\"n\":2}" {
		t.Fatalf("got %q closed=%v", msg, closed)
	}
}

func TestBatchQueuedStopsAtTheCap(t *testing.T) {
	queue := make(chan []byte, 64)
	frame := []byte(`{"pad":"` + strings.Repeat("x", 4<<10) + `"}`)
	for range cap(queue) {
		queue <- frame
	}
	msg, _, _ := batchQueued(nil, frame, queue)
	if len(msg) > maxBatch+len(frame)+1 || len(queue) == 0 {
		t.Fatalf("batch of %d bytes with %d left; cap is %d", len(msg), len(queue), maxBatch)
	}
	if n := bytes.Count(msg, []byte{'\n'}) + 1; n < 2 {
		t.Fatalf("only %d frames batched", n)
	}
}

func TestHoldBack(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	const window = 40 * time.Millisecond
	tests := []struct {
		name      string
		lastWrite time.Time
		want      time.Duration
	}{
		{"never written", time.Time{}, 0},
		{"after a quiet spell", now.Add(-time.Second), 0},
		{"exactly a window ago", now.Add(-window), 0},
		{"right after a write", now, window},
		{"part way through", now.Add(-window / 4), window * 3 / 4},
	}
	for _, tt := range tests {
		if got := holdBack(tt.lastWrite, now, window); got != tt.want {
			t.Errorf("%s: holdBack = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestCoalesceWindowGrowsWithTheCrowd(t *testing.T) {
	tests := []struct {
		online int64
		want   time.Duration
	}{
		{0, 40 * time.Millisecond},
		{1000, 40 * time.Millisecond},
		{2000, 40 * time.Millisecond},
		{3000, 60 * time.Millisecond},
		{4900, 98 * time.Millisecond},
		{5000, 100 * time.Millisecond},
		{10000, 200 * time.Millisecond},
		{50000, 200 * time.Millisecond},
	}
	for _, tt := range tests {
		if got := coalesceWindow(tt.online); got != tt.want {
			t.Errorf("coalesceWindow(%d) = %v, want %v", tt.online, got, tt.want)
		}
	}
}

// A burst that fills half the queue ends a held-back write's wait at once,
// so a join or leave storm never overflows a listener's queue.
func TestBurstEndsTheHoldEarly(t *testing.T) {
	c := &Client{send: make(chan []byte, sendBuffer), hurry: make(chan struct{}, 1)}
	done := make(chan time.Duration)
	go func() {
		t0 := time.Now()
		c.waitOrHurry(time.Second)
		done <- time.Since(t0)
	}()
	time.Sleep(10 * time.Millisecond)
	for range hurryAt {
		c.deliver([]byte(`{"type":"presence"}`))
	}
	select {
	case waited := <-done:
		if waited > 200*time.Millisecond {
			t.Errorf("waited %v after the queue filled", waited)
		}
	case <-time.After(time.Second / 2):
		t.Fatal("the hold was not ended by the burst")
	}
}

// A client whose writer has stopped takes no more frames, so its full
// queue is not counted as a listener falling behind.
func TestClosedClientIsNotASlowDrop(t *testing.T) {
	var stats hubStats
	c := &Client{send: make(chan []byte, 1), hurry: make(chan struct{}, 1), stats: &stats}
	c.close()
	for range 5 {
		c.deliver([]byte(`{}`))
	}
	if n := stats.slowDrops.Load(); n != 0 {
		t.Fatalf("drops = %d, want 0", n)
	}
}
