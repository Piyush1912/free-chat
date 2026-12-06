package chat

import (
	"slices"

	"github.com/v3danth/free-chat/internal/user"
)

// OnlineIDs lists everyone connected right now.
func (h *Hub) OnlineIDs() []uint64 {
	h.mu.RLock()
	defer h.mu.RUnlock()
	ids := make([]uint64, 0, len(h.clients))
	for uid := range h.clients {
		ids = append(ids, uid)
	}
	return ids
}

// OnlineUser is a connected user's live row (see auth.Presence).
func (h *Hub) OnlineUser(uid uint64) (user.User, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	c, ok := h.clients[uid]
	if !ok {
		return user.User{}, false
	}
	return c.user, true
}

// selfWithCity is what u sees about themselves: their own city too, even
// when they hide it from others, so the settings screen can name what is
// hidden.
func selfWithCity(u user.User, city string) user.Self {
	self := user.ToSelf(u)
	self.City = city
	return self
}

// selfOf is u's Self with the city of their live socket. The city is
// never stored, so only the hub knows it; offline, there is none.
func (h *Hub) selfOf(u user.User) user.Self {
	h.mu.RLock()
	var city string
	if c, ok := h.clients[u.ID]; ok {
		city = c.city
	}
	h.mu.RUnlock()
	return selfWithCity(u, city)
}

// IsNameOnline reports whether someone connected answers to name. Sign-up
// asks before handing out a name, and then takes the name over in the
// users table, so both must agree on when two names are the same: case
// and accents ignored (user.NameKey). Otherwise "séc" could sign up
// while "sec" is online and end their session.
func (h *Hub) IsNameOnline(name string) bool {
	key := user.NameKey(name)
	for _, online := range h.onlineNames() {
		if user.NameKey(online) == key {
			return true
		}
	}
	return false
}

// onlineNames copies the names of everyone connected, so they can be
// folded without holding the lock.
func (h *Hub) onlineNames() []string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	names := make([]string, 0, len(h.clients))
	for _, c := range h.clients {
		names = append(names, c.user.Profile.Name)
	}
	return names
}

// Forget drops room history the database no longer has: messages older
// than beforeID (retention) and anything sent by the given deleted users.
func (h *Hub) Forget(beforeID uint64, senders []uint64) {
	gone := make(map[uint64]bool, len(senders))
	for _, id := range senders {
		gone[id] = true
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, r := range h.rooms {
		r.recent = slices.DeleteFunc(r.recent, func(ev chatEvent) bool { return ev.ID < beforeID || gone[ev.SenderID] })
	}
}

// PhotosShared reports whether a and b both chose to get closer, so each
// sees the other's profile photo.
func (h *Hub) PhotosShared(a, b uint64) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	d, ok := h.doors[pairOf(a, b)]
	return ok && d.isClose()
}
