package fanout

import (
	"slices"
	"sync"
	"sync/atomic"
)

// A Topic is a log many connections read, like a market-data feed: a
// message is published once, in O(1), and each subscriber keeps a cursor
// (how far it has read). Each pass sends every subscriber the log from its
// cursor on, after the subscriber's own queue, and the batch frame for a
// stretch of log is made once and shared (memo.go). Before this, a room
// line was queued on every listener: a lock and an append each, 19% of the
// CPU at 12,000 people (docs/perf/design-room-log.md).
//
// Lock order: Topic.mu, then Conn.mu, then Sender.mu.
type Topic struct {
	s *Sender

	mu    sync.Mutex
	log   []topicItem // entries base, base+1, ...
	base  uint64
	subs  map[*Conn]struct{}
	dirty bool // queued for the sender's next pass

	// head is base+len(log), readable without the lock, so a backlogged
	// subscriber can tell it has more to read.
	head atomic.Uint64

	// Owned by the sender goroutine, for the pass running now.
	snap     []item             // entries snapBase..snapEnd as items
	snapSkp  [][]*Conn          // each snap entry's skip list
	snapBase uint64             // sequence number of snap[0]
	snapSkip map[*Conn]struct{} // subscribers named in any skip list in snap
	passMin  uint64             // the lowest cursor seen this pass
	passNo   uint64             // the pass snap belongs to
}

// topicItem is one published message and the subscribers that must not
// get it.
type topicItem struct {
	msg  []byte
	skip []*Conn
}

// NewTopic makes an empty topic on s.
func (s *Sender) NewTopic() *Topic {
	return &Topic{s: s, subs: make(map[*Conn]struct{})}
}

// Subscribe makes c read every message published from now on. Anything
// queued on c before (with Send) still goes out first.
func (t *Topic) Subscribe(c *Conn) {
	t.mu.Lock()
	defer t.mu.Unlock()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	c.subs = slices.DeleteFunc(c.subs, func(r topicRead) bool { return r.t == t })
	c.subs = append(c.subs, topicRead{t: t, cursor: t.base + uint64(len(t.log))})
	t.subs[c] = struct{}{}
}

// Unsubscribe stops c reading t; what it has not read yet is not sent.
func (t *Topic) Unsubscribe(c *Conn) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.subs, c)
	if len(t.subs) == 0 {
		t.dropLogLocked()
	}
	c.mu.Lock()
	c.subs = slices.DeleteFunc(c.subs, func(r topicRead) bool { return r.t == t })
	c.mu.Unlock()
}

// Publish appends msg for every subscriber except those in skip. msg must
// not be changed afterwards. It never blocks on a subscriber.
func (t *Topic) Publish(msg []byte, skip []*Conn) {
	t.mu.Lock()
	if len(t.subs) == 0 {
		t.dropLogLocked() // nobody would ever read it
		t.mu.Unlock()
		return
	}
	t.log = append(t.log, topicItem{msg: msg, skip: skip})
	t.head.Store(t.base + uint64(len(t.log)))
	queue := !t.dirty && len(t.subs) > 0
	t.dirty = t.dirty || queue
	t.mu.Unlock()
	if queue {
		s := t.s
		s.mu.Lock()
		s.topics = append(s.topics, t)
		s.mu.Unlock()
		s.signal(s.wake)
	}
}

// snapshot takes the log for this pass and adds every subscriber to the
// pass's connections. The caller is the sender goroutine.
func (t *Topic) snapshot(add func(*Conn)) {
	t.mu.Lock()
	t.dirty = false
	t.snapBase = t.base
	t.snap, t.snapSkp = t.snap[:0], t.snapSkp[:0]
	clear(t.snapSkip)
	for _, e := range t.log {
		t.snap = append(t.snap, item{msg: e.msg})
		t.snapSkp = append(t.snapSkp, e.skip)
		for _, c := range e.skip {
			if t.snapSkip == nil {
				t.snapSkip = make(map[*Conn]struct{})
			}
			t.snapSkip[c] = struct{}{}
		}
	}
	t.passMin = t.base + uint64(len(t.log))
	for c := range t.subs {
		add(c)
	}
	t.mu.Unlock()
}

// segment is what c reads this pass from cursor: the shared slice of log
// items, or a filtered copy when c is in a skip list.
func (t *Topic) segment(c *Conn, cursor uint64, scratch []item) []item {
	seg := t.snap[cursor-t.snapBase:]
	if _, skipped := t.snapSkip[c]; !skipped {
		return seg
	}
	skips := t.snapSkp[cursor-t.snapBase:]
	out := scratch[:0]
	for i, it := range seg {
		if !contains(skips[i], c) {
			out = append(out, it)
		}
	}
	return out
}

func contains(conns []*Conn, c *Conn) bool {
	for _, x := range conns {
		if x == c {
			return true
		}
	}
	return false
}

// trim drops the entries every subscriber has read (passMin, from this
// pass). Entries published during the pass are kept.
func (t *Topic) trim() {
	clear(t.snap) // the pass is done with them; do not hold the messages
	clear(t.snapSkp)
	t.snap, t.snapSkp = t.snap[:0], t.snapSkp[:0]
	t.mu.Lock()
	defer t.mu.Unlock()
	if n := int(t.passMin - t.base); n > 0 && n <= len(t.log) {
		clear(t.log[:n])
		t.log = t.log[n:]
		t.base = t.passMin
		if cap(t.log) > 4*len(t.log)+64 {
			t.log = append([]topicItem(nil), t.log...) // let a burst's memory go
		}
	}
}

// requeue puts t on the next pass, for a subscriber that could not read
// it in this one (its socket was backlogged).
func (t *Topic) requeue() {
	t.mu.Lock()
	queue := !t.dirty
	t.dirty = true
	t.mu.Unlock()
	if queue {
		s := t.s
		s.mu.Lock()
		s.topics = append(s.topics, t)
		s.mu.Unlock()
		s.signal(s.wake)
	}
}

// dropLogLocked forgets every entry, for a topic nobody reads. The caller
// holds t.mu. A pass already holding a snapshot keeps its own copy.
func (t *Topic) dropLogLocked() {
	t.base += uint64(len(t.log))
	t.log = nil
}
