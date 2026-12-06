package chat

import (
	"github.com/v3danth/free-chat/internal/karma"
	"github.com/v3danth/free-chat/internal/message"
	"github.com/v3danth/free-chat/internal/user"
)

// pair is an unordered pair of users; a door is the private chat between them.
type pair struct{ lo, hi uint64 }

// other is the second person in p, if id is one of them.
func (p pair) other(id uint64) (uint64, bool) {
	switch id {
	case p.lo:
		return p.hi, true
	case p.hi:
		return p.lo, true
	}
	return 0, false
}

func pairOf(a, b uint64) pair {
	if a > b {
		a, b = b, a
	}
	return pair{a, b}
}

// door: the knocker's first message is a knock; the other side replying
// opens it. Doors live while both people are online or away (see absence).
type door struct {
	knocker uint64
	open    bool
	// knock is the knocker's message while the door is shut, replayed in
	// hello so a reload shows what is waiting.
	knock *knockView
	// closer holds who asked to get closer. Photos are shared only once both
	// have, so neither side is ever shown more than they agreed to.
	closer map[uint64]bool
	// lines counts each side's messages once the door is open, for karma's
	// long conversation; long is set once it has been counted.
	lines map[uint64]int
	long  bool
}

// longChatLines is how many lines each side must write for a long
// conversation (karma.LongChat). A placeholder, like karma.Rules.
const longChatLines = 20

// countLineLocked counts a line from from in an open door and reports
// whether the door just became a long conversation. The caller holds h.mu.
func (d *door) countLineLocked(from uint64) bool {
	if d.lines == nil {
		d.lines = make(map[uint64]int, 2)
	}
	d.lines[from]++
	if d.long || len(d.lines) < 2 {
		return false
	}
	for _, n := range d.lines {
		if n < longChatLines {
			return false
		}
	}
	d.long = true
	return true
}

func (d *door) isClose() bool { return len(d.closer) == 2 }

// ladder is the door's reveal state as seen by viewer, who is talking to other.
func (d *door) ladder(viewer, other uint64) ladderView {
	return ladderView{AskedByMe: d.closer[viewer], AskedByThem: d.closer[other], Close: d.isClose()}
}

func (h *Hub) sendDM(c *Client, cmd dmCmd) error {
	if cmd.to == c.id() {
		return errSelf
	}
	// Cheap checks first, so a refused knock does not spend rate limit.
	h.mu.RLock()
	peer, err := h.reachableLocked(c, cmd.to)
	if err != nil {
		h.mu.RUnlock()
		return err
	}
	isKnock, _, doorErr := h.knockLocked(c, peer, cmd.mediaID != 0, false)
	d := h.doors[pairOf(c.id(), cmd.to)]
	isClose := d != nil && d.isClose()
	h.mu.RUnlock()
	if doorErr != nil {
		return doorErr
	}

	out, err := h.prepare(c, cmd.content, cmd.mediaID, cmd.confirm, destination{user: cmd.to, isClose: isClose})
	if err != nil {
		return err
	}
	if isKnock && !h.KnockLimiter.Allow(c.id()) {
		h.karma(c.id(), karma.RateLimited)
		return errTooManyKnock
	}
	m := message.NewDirect(h.IDs.Next(), cmd.to, c.id(), out.name, out.body, out.att.ID)
	m.ViewOnce = cmd.once

	h.mu.Lock()
	if peer, err = h.reachableLocked(c, cmd.to); err != nil {
		h.mu.Unlock()
		return err
	}
	knock, opened, err := h.knockLocked(c, peer, cmd.mediaID != 0, true)
	if err != nil {
		h.mu.Unlock()
		return err
	}
	ev := directEvent(m, h.pairImage(m, out.att), knock, out.filtered)
	if knock {
		h.doors[pairOf(c.id(), cmd.to)].knock = &knockView{ID: ev.ID, From: ev.From, Content: ev.Content, Timestamp: ev.Timestamp}
	}
	frame := encode(ev)
	h.introduceLocked(c, peer)
	peer.deliver(frame)
	c.deliver(frame) // echo: the sender learns the id and the filtered text
	if opened {
		c.deliver(encode(doorEvent{Type: "door", With: user.ToKnown(peer.user, peer.since)}))
		peer.deliver(encode(doorEvent{Type: "door", With: user.ToKnown(c.user, c.since)}))
	}
	long := !knock && !opened && h.doors[pairOf(c.id(), cmd.to)].countLineLocked(c.id())
	h.mu.Unlock()

	switch {
	case opened:
		h.karma(cmd.to, karma.KnockAnswered) // someone chose to talk to the knocker
	case long:
		h.karma(c.id(), karma.LongChat)
		h.karma(cmd.to, karma.LongChat)
	}
	if out.att.ID != 0 {
		h.karma(c.id(), karma.ImageShared)
	}
	h.store(m)
	return nil
}

// reachableLocked is the online person c may write to privately. Someone
// in their grace period still has a chat with c, so c is told they
// stepped away rather than that they are gone; nothing is held for them.
// The caller holds h.mu.
func (h *Hub) reachableLocked(c *Client, target uint64) (*Client, error) {
	peer, online := h.clients[target]
	switch {
	case online && !blockedLocked(c, peer):
		return peer, nil
	case !online && h.isAwayFromLocked(c.id(), target):
		return nil, errAway
	}
	return nil, errUnavailable
}

// isAwayFromLocked reports whether target is in their grace period with a
// door to uid still waiting. The caller holds h.mu.
func (h *Hub) isAwayFromLocked(uid, target uint64) bool {
	_, away := h.absent[target]
	_, door := h.doors[pairOf(uid, target)]
	return away && door
}

// knockRefusals says why each limited policy turns a sender away, so a
// guest knows that becoming a member would let them through.
var knockRefusals = map[user.KnockPolicy]error{
	user.KnocksMembers: errMembersOnly,
	user.KnocksWomen:   errWomenOnly,
	user.KnocksMen:     errMenOnly,
}

// knockRefusal is why policy turns sender away, or nil when it admits
// them. It sees the sender's stored gender, never their card.
func knockRefusal(policy user.KnockPolicy, sender user.User) error {
	if policy.Admits(sender) {
		return nil
	}
	if err, ok := knockRefusals[policy]; ok {
		return err
	}
	return errNoKnocks
}

// knockLocked decides what a private message from -> to means. Without
// commit it only checks; with commit it records the transition. Knocks are
// text only and photos wait until both choose to get closer, so nobody
// receives a photo they did not ask for.
func (h *Hub) knockLocked(from, to *Client, hasImage, commit bool) (knock, opened bool, err error) {
	k := pairOf(from.id(), to.id())
	d, ok := h.doors[k]
	switch {
	case !ok:
		if hasImage {
			return false, false, errKnockImage
		}
		if h.declined[k] == to.id() {
			return false, false, errDeclined
		}
		if err := knockRefusal(to.user.Settings.KnocksFrom, from.user); err != nil {
			return false, false, err
		}
		if commit {
			h.doors[k] = &door{knocker: from.id()}
		}
		return true, false, nil
	case d.open:
		if hasImage && !d.isClose() {
			return false, false, errPhotoLater
		}
		return false, false, nil
	case d.knocker == from.id():
		return false, false, errWaitReply
	case hasImage: // a reply opens the door, but the chat is not close yet
		return false, false, errPhotoLater
	default:
		if commit {
			d.open = true
			d.knock = nil
		}
		return false, true, nil
	}
}

// openPeerLocked is the precondition shared by every command that only an
// open chat may send, so the rule lives in one place. The caller holds h.mu.
func (h *Hub) openPeerLocked(c *Client, target uint64) (*Client, *door, error) {
	peer, online := h.clients[target]
	d, ok := h.doors[pairOf(c.id(), target)]
	switch {
	case !ok || !d.open:
		return nil, nil, errNotOpen
	case !online:
		return nil, nil, errAway
	}
	return peer, d, nil
}

// askCloser records that c wants to climb the reveal ladder with target.
// Once both have asked, each receives the other's photo.
func (h *Hub) askCloser(c *Client, target uint64) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	peer, d, err := h.openPeerLocked(c, target)
	if err != nil {
		return err
	}
	if d.closer == nil {
		d.closer = make(map[uint64]bool, 2)
	}
	wasClose := d.isClose()
	d.closer[c.id()] = true
	if !wasClose && d.isClose() { // once, as both have now chosen it
		h.karma(c.id(), karma.GotCloser)
		h.karma(target, karma.GotCloser)
	}

	mine := closerEvent{Type: "closer", With: target, ladderView: d.ladder(c.id(), target)}
	theirs := closerEvent{Type: "closer", With: c.id(), ladderView: d.ladder(target, c.id())}
	if d.isClose() {
		peerPhoto := user.ToRevealed(peer.user, peer.since, h.photoFor(peer.user, c.id()))
		myPhoto := user.ToRevealed(c.user, c.since, h.photoFor(c.user, peer.id()))
		mine.Peer, theirs.Peer = &peerPhoto, &myPhoto
	}
	c.deliver(encode(mine))
	peer.deliver(encode(theirs))
	return nil
}

// promiseTomorrow tells target that c would like to pick the chat up
// again. The client keeps the promise; the server only passes it on.
func (h *Hub) promiseTomorrow(c *Client, target uint64) error {
	h.mu.RLock()
	defer h.mu.RUnlock()
	peer, _, err := h.openPeerLocked(c, target)
	if err != nil {
		return err
	}
	peer.deliver(encode(tomorrowEvent{Type: "tomorrow", From: c.id()}))
	return nil
}

// decline turns down a knock c received. Only the person knocked may
// decline, and only while the door is still shut; an open chat ends by
// leaving or blocking.
func (h *Hub) decline(c *Client, knocker uint64) error {
	k := pairOf(c.id(), knocker)
	h.mu.Lock()
	defer h.mu.Unlock()
	d, ok := h.doors[k]
	if !ok || d.open || d.knocker != knocker {
		return errNoKnock
	}
	delete(h.doors, k)
	h.declined[k] = c.id()
	h.karma(knocker, karma.KnockDeclined)
	c.deliver(encode(doorClosedEvent{Type: "door_closed", With: knocker, Reason: "declined", ByMe: true}))
	if peer, online := h.clients[knocker]; online {
		peer.deliver(encode(doorClosedEvent{Type: "door_closed", With: c.id(), Reason: "declined"}))
	}
	return nil
}
