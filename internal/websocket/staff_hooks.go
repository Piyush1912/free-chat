package websocket

import "time"

// SignOut ends a live session after logout (see auth.Presence). The live
// row's token version moves with the table's, so Resume refuses the old
// token at once, before the closed socket unregisters.
func (h *Hub) SignOut(userID uint64) {
	h.mu.Lock()
	c := h.clients[userID]
	if c != nil {
		c.user.TokenVersion++
	}
	h.mu.Unlock()
	if c != nil {
		c.close()
	}
}

// Unmute lifts a mute on a live connection at once: the hub checks the
// live row's MutedUntil before every line, so clearing only the table
// would keep the person silent until they reconnect.
func (h *Hub) Unmute(userID uint64) {
	h.mu.Lock()
	c := h.clients[userID]
	if c != nil {
		c.user.MutedUntil = nil
	}
	h.mu.Unlock()
	if c != nil {
		c.deliver(noticeFrame("unmuted", "A moderator lifted your mute. You can write again.", time.Time{}))
	}
}
