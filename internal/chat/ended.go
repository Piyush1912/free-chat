package chat

import (
	"context"
	"slices"
	"time"

	"github.com/v3danth/free-chat/internal/user"
)

// Letters after a chat: when an open chat between two members ends, each
// may still write the other one letter for letterWindow, even once the
// other has gone. Chats leave no record, so the hub keeps only who the
// chat was with, their name (public on the card, for hello), and when the
// window closes, in memory, and drops it when the window closes.

const (
	// letterWindow is how long after a chat ends its two members may still
	// write each other a letter. Long enough to sleep on it, short enough
	// that a stranger from last week cannot write out of nowhere.
	letterWindow = 24 * time.Hour
	// maxEndedPerPerson bounds one person's list; the oldest go first. A
	// person who ends more chats than this in a day is not writing letters.
	maxEndedPerPerson = 50
	// maxEndedPeople bounds the whole map. Past it, new ended chats offer
	// no letter until the sweep frees room.
	maxEndedPeople = 200_000
)

// endedChat is one side's note of a chat that ended: who it was with, and
// until when a letter may follow.
type endedChat struct {
	with  uint64
	name  string
	until time.Time
}

// canExchangeLetters reports whether a and b may write each other letters:
// letters wait in the database, so both need accounts that outlive a visit.
func canExchangeLetters(a, b user.User) bool {
	return a.Kind == user.KindMember && b.Kind == user.KindMember
}

// withEnded is list with e added: expired notes and an older note about
// the same person dropped, and the oldest cut once over the cap. It
// returns a new slice, so a list handed out earlier never changes.
func withEnded(list []endedChat, e endedChat, now time.Time) []endedChat {
	out := make([]endedChat, 0, min(len(list)+1, maxEndedPerPerson))
	for _, old := range list {
		if old.with != e.with && old.until.After(now) {
			out = append(out, old)
		}
	}
	if len(out) == maxEndedPerPerson {
		out = slices.Delete(out, 0, 1) // the list is oldest first
	}
	return append(out, e)
}

// recordEndedLocked notes that the open chat between a and b ended at
// now, so each may still write the other a letter, and returns when that
// chance ends in Unix seconds, as door_closed sends it (0 when they cannot
// exchange letters). The caller holds h.mu.
func (h *Hub) recordEndedLocked(a, b *Client, now time.Time) int64 {
	if !canExchangeLetters(a.user, b.user) {
		return 0
	}
	until := now.Add(letterWindow)
	if !h.noteEndedLocked(a.id(), endedChat{with: b.id(), name: b.user.Profile.Name, until: until}, now) ||
		!h.noteEndedLocked(b.id(), endedChat{with: a.id(), name: a.user.Profile.Name, until: until}, now) {
		h.forgetEndedLocked(a.id(), b.id()) // never one side only
		return 0
	}
	return until.Unix()
}

// noteEndedLocked adds e to owner's list and reports whether there was
// room. The caller holds h.mu.
func (h *Hub) noteEndedLocked(owner uint64, e endedChat, now time.Time) bool {
	list, ok := h.ended[owner]
	if !ok && len(h.ended) >= maxEndedPeople {
		return false
	}
	h.ended[owner] = withEnded(list, e, now)
	return true
}

// forgetEndedLocked drops the notes a and b keep of each other, so a
// block also ends the chance of a letter. The caller holds h.mu.
func (h *Hub) forgetEndedLocked(a, b uint64) {
	h.dropEndedLocked(a, b)
	h.dropEndedLocked(b, a)
}

// dropEndedLocked removes owner's note about with. The caller holds h.mu.
func (h *Hub) dropEndedLocked(owner, with uint64) {
	h.removeEndedLocked(owner, func(e endedChat) bool { return e.with == with })
}

// removeEndedLocked removes owner's notes that match, and owner's entry
// once none are left, so the map holds only people with a note. Lists
// are replaced, never changed in place. The caller holds h.mu.
func (h *Hub) removeEndedLocked(owner uint64, match func(endedChat) bool) {
	list, ok := h.ended[owner]
	if !ok || !slices.ContainsFunc(list, match) {
		return
	}
	kept := slices.DeleteFunc(slices.Clone(list), match)
	if len(kept) == 0 {
		delete(h.ended, owner)
		return
	}
	h.ended[owner] = kept
}

// mayLetterAfterLocked reports whether c may write a letter to target
// because their chat ended less than letterWindow ago and neither has
// blocked the other since. The caller holds h.mu.
func (h *Hub) mayLetterAfterLocked(c *Client, target uint64, now time.Time) bool {
	if _, blocked := c.blocked[target]; blocked {
		return false
	}
	for _, e := range h.ended[c.id()] {
		if e.with == target && e.until.After(now) {
			return true
		}
	}
	return false
}

// letterToLocked is the list hello sends: the people c may still write a
// letter to after a chat ended. The caller holds h.mu.
func (h *Hub) letterToLocked(c *Client, now time.Time) []letterToView {
	list := h.ended[c.id()]
	if len(list) == 0 {
		return nil
	}
	views := make([]letterToView, 0, len(list))
	for _, e := range list {
		if _, blocked := c.blocked[e.with]; blocked || !e.until.After(now) {
			continue
		}
		views = append(views, letterToView{ID: e.with, Name: e.name, Until: e.until.Unix()})
	}
	return views
}

// RunEndedSweep drops expired notes of ended chats every interval, so
// people who never come back do not keep theirs past the window.
func (h *Hub) RunEndedSweep(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			h.pruneEnded(now)
		}
	}
}

// pruneEnded removes every note whose window closed before now.
func (h *Hub) pruneEnded(now time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	expired := func(e endedChat) bool { return !e.until.After(now) }
	for owner := range h.ended {
		h.removeEndedLocked(owner, expired)
	}
}
