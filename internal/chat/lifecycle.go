package chat

import (
	"math"
	"time"

	"github.com/v3danth/free-chat/internal/karma"
	"github.com/v3danth/free-chat/internal/user"
)

func (h *Hub) register(c *Client) {
	h.stats.connects.Add(1)
	h.mu.Lock()
	if old, ok := h.clients[c.id()]; ok {
		h.creditTimeLocked(old) // it will not count as current when it unregisters
		h.detachLocked(old)     // a reconnect replaces the old socket; doors survive
		c.spam = old.spam
	}
	h.welcomeBackLocked(c)
	h.clients[c.id()] = c
	h.stats.online.Store(int64(len(h.clients)))

	h.peopleChangedLocked()
	// The people list goes first, so the client has it when hello arrives.
	h.sendPeopleLocked(c)
	doors := []doorView{}
	for p, d := range h.doors {
		if other, ok := p.other(c.id()); ok {
			doors = append(doors, h.doorViewLocked(d, c.id(), other))
		}
	}
	card := c.compact
	// hello goes out before the lock is released, so nothing sent to this
	// client (a DM, someone else's join) can arrive ahead of it.
	c.deliver(encode(helloEvent{
		Type:  "hello",
		You:   selfWithCity(c.user, c.city),
		Rooms: h.roomList,
		RateLimit: rateLimitView{
			Remaining: h.Limiter.Remaining(c.id()),
			ResetIn:   int64(math.Ceil(h.Limiter.ResetIn(c.id()).Seconds())),
		},
		Pace:      h.paceView(),
		Doors:     doors,
		Places:    h.placeViewsLocked(c.places),
		TagRooms:  h.placeViewsLocked(c.tagRooms),
		In:        h.startRoomsLocked(c),
		FirstRoom: h.firstRoomLocked(c.places),
		LetterTo:  h.letterToLocked(c, time.Now()),
		Busy:      h.busyLocked(c.places),
	}))
	h.mu.Unlock()

	h.announce(c, "join", card)
	h.touch(c.id())
}

// doorViewLocked is door d as viewer sees it in hello. A peer who is away
// is sent with their card, because viewer's list of who is online no
// longer has them. The caller holds h.mu.
func (h *Hub) doorViewLocked(d *door, viewer, other uint64) doorView {
	v := doorView{With: other, Open: d.open, KnockedByMe: !d.open && d.knocker == viewer,
		Knock: d.knock, ladderView: d.ladder(viewer, other)}
	peer, online := h.clients[other]
	if !online {
		a, away := h.absent[other]
		if !away {
			return v
		}
		peer, v.Away, v.Card = a.last, true, a.last.card
	}
	if d.isClose() {
		revealed := user.ToRevealed(peer.user, peer.since, h.photoFor(peer.user, viewer))
		v.Peer = &revealed
	}
	return v
}

func (h *Hub) unregister(c *Client) {
	h.mu.Lock()
	h.detachLocked(c)
	current := h.clients[c.id()] == c
	if current {
		h.creditTimeLocked(c)
		delete(h.clients, c.id())
		h.peopleChangedLocked()
		h.stats.online.Store(int64(len(h.clients)))
		h.holdChatsLocked(c)
	}
	h.mu.Unlock()

	if current {
		h.announce(c, "leave", nil)
		h.touch(c.id())
	}
}

// holdChatsLocked starts c's grace period when c leaves anything worth
// keeping: a door, a declined knock, or a run of repeated lines. Their
// peers see them leave the room at once, but the chats wait RejoinGrace
// for them to reconnect. The caller holds h.mu.
func (h *Hub) holdChatsLocked(c *Client) {
	if h.closed {
		return
	}
	uid := c.id()
	repeating := c.spam.lines.isRecent(time.Now())
	if !repeating && !h.hasChatsLocked(uid) {
		return
	}
	a := &absence{last: c}
	a.timer = time.AfterFunc(h.RejoinGrace, func() { h.endAbsence(uid, a) })
	h.absent[uid] = a
}

// hasChatsLocked reports whether uid is in a door or a declined pair. The
// caller holds h.mu.
func (h *Hub) hasChatsLocked(uid uint64) bool {
	for p := range h.doors {
		if p.lo == uid || p.hi == uid {
			return true
		}
	}
	for p := range h.declined {
		if p.lo == uid || p.hi == uid {
			return true
		}
	}
	return false
}

// welcomeBackLocked ends c's grace period when they reconnect in time, so
// their chats go on and their run of repeated lines still counts. The
// caller holds h.mu.
func (h *Hub) welcomeBackLocked(c *Client) {
	a, ok := h.absent[c.id()]
	if !ok {
		return
	}
	a.timer.Stop()
	delete(h.absent, c.id())
	c.spam = a.last.spam
}

// endAbsence runs when a's grace period is over: the person did not come
// back, so their chats end as if they had just left. A timer that fires
// as they reconnect finds a gone from absent and does nothing.
func (h *Hub) endAbsence(uid uint64, a *absence) {
	h.mu.Lock()
	if h.absent[uid] != a {
		h.mu.Unlock()
		return
	}
	delete(h.absent, uid)
	closed := h.endChatsLocked(a.last, time.Now())
	h.mu.Unlock()

	for _, cd := range closed {
		cd.peer.deliver(encode(doorClosedEvent{Type: "door_closed", With: uid, Reason: "left", LetterUntil: cd.letterUntil}))
	}
}

// closedDoor is a peer to tell that their chat with someone who left has
// ended, and until when they may still write them a letter (0: no letter).
type closedDoor struct {
	peer        *Client
	letterUntil int64
}

// endChatsLocked removes every door and declined pair of leaver, noting
// each open chat between members so a letter may follow it, and returns
// the online peers whose door closed, who must be told. The caller holds
// h.mu.
func (h *Hub) endChatsLocked(leaver *Client, now time.Time) []closedDoor {
	uid := leaver.id()
	var closed []closedDoor
	for p, d := range h.doors {
		other, ok := p.other(uid)
		if !ok {
			continue
		}
		delete(h.doors, p)
		var until int64
		if peer := h.presentLocked(other); d.open && peer != nil {
			until = h.recordEndedLocked(leaver, peer, now)
		}
		if peer, online := h.clients[other]; online {
			closed = append(closed, closedDoor{peer: peer, letterUntil: until})
		}
	}
	for p := range h.declined {
		if p.lo == uid || p.hi == uid {
			delete(h.declined, p)
		}
	}
	return closed
}

// presentLocked is uid's live connection, or the last one while they are
// in their grace period; nil when they are gone. The caller holds h.mu.
func (h *Hub) presentLocked(uid uint64) *Client {
	if c, online := h.clients[uid]; online {
		return c
	}
	if a, away := h.absent[uid]; away {
		return a.last
	}
	return nil
}

// Close disconnects everyone; used on server shutdown.
func (h *Hub) Close() {
	if h.reader != nil {
		defer h.reader.Close() // last: the sender removes its sockets first
	}
	if h.sender != nil {
		defer h.sender.Close() // after the close frames are queued
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for _, c := range h.clients {
		h.detachLocked(c)
	}
	for uid, a := range h.absent {
		a.timer.Stop()
		delete(h.absent, uid)
	}
}

func (h *Hub) detachLocked(c *Client) {
	for rid := range c.rooms {
		h.leaveLocked(c, rid)
	}
	c.close()
}

func (h *Hub) leaveLocked(c *Client, rid uint64) {
	delete(c.rooms, rid)
	if r, ok := h.rooms[rid]; ok {
		delete(r.members, c)
		delete(r.plain, c)
		if len(r.members) == 0 {
			r.emptySince = time.Now()
		}
		if r.topic != nil && c.fan != nil {
			r.topic.Unsubscribe(c.fan)
		}
	}
}

// paceView is the burst limit for hello, or nil when there is none.
func (h *Hub) paceView() *paceView {
	if h.BurstLimiter == nil {
		return nil
	}
	cfg := h.BurstLimiter.Config()
	return &paceView{Lines: cfg.Rate, Seconds: int64(cfg.Window / time.Second)}
}

// defaultKarmaTimeUnit is the time in the room worth one karma.TimeOnline.
const defaultKarmaTimeUnit = 10 * time.Minute

// creditTimeLocked gives karma for c's time online, one event per
// KarmaTimeUnit (karma caps them per day). The caller holds h.mu.
func (h *Hub) creditTimeLocked(c *Client) {
	unit := h.KarmaTimeUnit
	if unit <= 0 {
		unit = defaultKarmaTimeUnit
	}
	for range int(time.Since(c.since) / unit) {
		h.karma(c.id(), karma.TimeOnline)
	}
}
