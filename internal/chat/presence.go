package chat

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/v3danth/free-chat/internal/user"
)

// Presence notices (someone joined, changed their card, or left) go to
// everyone online. Sent one by one, a join storm of n people costs n*n
// deliveries in a few seconds: at 5,000 online that filled listeners'
// queues and dropped them, and was the largest cost at capacity. Batched,
// each listener gets one write per PresenceEvery however many people came
// and went, and a person who joins and leaves within one batch costs one
// notice, not two.

// presenceChange is the latest notice about one person.
type presenceChange struct {
	about *Client
	event string // "join", "update" or "leave"
	card  json.RawMessage
}

// merged is the change that replaces c when next follows within one
// batch. The later change wins, except that a card edit right after a
// join is still news of a join: listeners have not heard of them yet.
func (c presenceChange) merged(next presenceChange) presenceChange {
	if c.event == "join" && next.event == "update" {
		next.event = "join"
	}
	return next
}

// presenceQueue holds the changes waiting for the next batch. Its mutex is
// taken inside Hub.mu, never the other way round.
type presenceQueue struct {
	mu      sync.Mutex
	pending map[uint64]presenceChange
	order   []uint64 // first change first, so a batch reads in time order
}

func (q *presenceQueue) add(ch presenceChange) {
	q.mu.Lock()
	defer q.mu.Unlock()
	uid := ch.about.id()
	if prev, ok := q.pending[uid]; ok {
		q.pending[uid] = prev.merged(ch)
		return
	}
	if q.pending == nil {
		q.pending = make(map[uint64]presenceChange)
	}
	q.pending[uid] = ch
	q.order = append(q.order, uid)
}

// take empties the queue and returns its changes in order.
func (q *presenceQueue) take() []presenceChange {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.order) == 0 {
		return nil
	}
	out := make([]presenceChange, len(q.order))
	for i, uid := range q.order {
		out[i] = q.pending[uid]
	}
	clear(q.pending)
	q.order = q.order[:0]
	return out
}

// pendingJoin is the frame announcing uid, if their join has not gone out.
func (q *presenceQueue) pendingJoin(uid uint64) ([]byte, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	ch, ok := q.pending[uid]
	if !ok || ch.event != "join" {
		return nil, false
	}
	return presenceFrame(ch.event, uid, ch.card), true
}

// announce tells everyone else about a change to c, at once when batching
// is off, otherwise with the next batch.
func (h *Hub) announce(c *Client, event string, card json.RawMessage) {
	if h.PresenceEvery <= 0 {
		h.broadcastPresence(c, presenceFrame(event, c.id(), card))
		return
	}
	h.presence.add(presenceChange{about: c, event: event, card: card})
}

// introduceLocked sends peer the join of c ahead of something from c, when
// that join is still waiting for its batch: a knock from someone the peer
// has not heard of yet would show up nameless. Repeating the join in the
// batch is harmless, joins are idempotent. The caller holds h.mu.
func (h *Hub) introduceLocked(c, peer *Client) {
	if frame, ok := h.presence.pendingJoin(c.id()); ok {
		peer.deliver(frame)
	}
}

// RunPresence sends the waiting presence changes every PresenceEvery
// until ctx ends, then sends the last batch.
func (h *Hub) RunPresence(ctx context.Context) {
	if h.PresenceEvery <= 0 {
		return
	}
	t := time.NewTicker(h.PresenceEvery)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			h.flushPresence()
		case <-ctx.Done():
			h.flushPresence()
			return
		}
	}
}

// flushPresence sends one frame of all waiting changes to everyone online.
// The frame is built once and shared; only a listener on either side of a
// block with someone in the batch gets their own copy without that person.
func (h *Hub) flushPresence() {
	changes := h.presence.take()
	if len(changes) == 0 {
		return
	}
	// The shared people list was built before these changes went out; a
	// newcomer from now on would miss them, so it is built again.
	h.mu.Lock()
	h.peopleGen++
	h.mu.Unlock()
	frames := make([][]byte, len(changes))
	shared := make([]byte, 0, len(changes)*256)
	for i, ch := range changes {
		frames[i] = presenceFrame(ch.event, ch.about.id(), ch.card)
		if i > 0 {
			shared = append(shared, '\n')
		}
		shared = append(shared, frames[i]...)
	}

	h.mu.RLock()
	defer h.mu.RUnlock()
	hiding := blockersOf(changes)
	for _, c := range h.clients {
		if hiding.includes(c) {
			if own := presenceFor(c, changes, frames); own != nil {
				c.deliver(own)
			}
			continue
		}
		c.deliver(shared)
	}
}

// blockSet is everyone on either side of a block with someone in a batch.
type blockSet struct {
	changed  map[uint64]struct{} // who the batch is about
	blockers map[uint64]struct{} // listed in the block list of one of them
}

// blockersOf is built once per batch, so checking each listener costs the
// length of their own block list rather than the size of the batch: a
// mass exodus is thousands of changes times thousands of listeners.
func blockersOf(changes []presenceChange) blockSet {
	s := blockSet{changed: make(map[uint64]struct{}, len(changes)), blockers: map[uint64]struct{}{}}
	for _, ch := range changes {
		s.changed[ch.about.id()] = struct{}{}
		for uid := range ch.about.blocked {
			s.blockers[uid] = struct{}{}
		}
	}
	return s
}

// includes reports whether c may not see someone in the batch.
func (s blockSet) includes(c *Client) bool {
	if _, ok := s.blockers[c.id()]; ok {
		return true
	}
	for uid := range c.blocked {
		if _, ok := s.changed[uid]; ok {
			return true
		}
	}
	return false
}

// presenceFor joins the frames c may see, or nil if none.
func presenceFor(c *Client, changes []presenceChange, frames [][]byte) []byte {
	var out []byte
	for i, ch := range changes {
		if blockedLocked(c, ch.about) {
			continue
		}
		if out != nil {
			out = append(out, '\n')
		}
		out = append(out, frames[i]...)
	}
	return out
}

// UpdateUser refreshes a live connection from a freshly read user row,
// after a profile edit or role change.
func (h *Hub) UpdateUser(u user.User) {
	h.mu.Lock()
	c := h.clients[u.ID]
	if c != nil {
		c.user = u
		c.refreshCardLocked()
		h.peopleChangedLocked()
	}
	h.mu.Unlock()
	if c != nil {
		h.publishCard(c)
	}
}

func (h *Hub) publishCard(c *Client) {
	h.mu.RLock()
	card := c.compact
	h.mu.RUnlock()
	h.announce(c, "update", card)
	c.deliver(presenceFrame("update", c.id(), card))
}

// broadcastPresence sends frame to everyone except about, skipping anyone
// on either side of a block with them.
func (h *Hub) broadcastPresence(about *Client, frame []byte) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, c := range h.clients {
		if c != about && !blockedLocked(c, about) {
			c.deliver(frame)
		}
	}
}
