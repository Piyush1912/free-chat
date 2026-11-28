package websocket

import (
	"slices"
	"time"

	"github.com/v3danth/free-chat/internal/message"
)

// Kick shows a notice and disconnects the user if online.
func (h *Hub) Kick(userID uint64, code, text string, until time.Time) {
	h.mu.Lock()
	c := h.clients[userID]
	h.mu.Unlock()
	if c != nil {
		c.deliver(noticeFrame(code, text, until))
		c.close()
	}
}

// Mute takes effect immediately for a live connection.
func (h *Hub) Mute(userID uint64, until time.Time) {
	h.mu.Lock()
	c := h.clients[userID]
	if c != nil {
		c.user.MutedUntil = &until
	}
	h.mu.Unlock()
	if c != nil {
		c.deliver(noticeFrame("muted", "A moderator muted you.", until))
	}
}

// ThankReporters tells everyone online whose report led to action that it
// did. People keep reporting, and keep coming back, when they see reports
// work.
func (h *Hub) ThankReporters(ids []uint64) {
	frame := noticeFrame("report_actioned", "A moderator acted on your report. Thank you for flagging it.", time.Time{})
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, uid := range ids {
		if c := h.clients[uid]; c != nil {
			c.deliver(frame)
		}
	}
}

// RemoveMessage pulls a message out of room history and off every screen
// that may be showing it.
func (h *Hub) RemoveMessage(m message.Message) {
	frame := encode(removedEvent{Type: "removed", MessageID: m.ID})
	h.mu.Lock()
	defer h.mu.Unlock()
	if !m.IsDirect() {
		if r, ok := h.rooms[m.RoomID]; ok {
			r.recent = slices.DeleteFunc(r.recent, func(ev chatEvent) bool { return ev.ID == m.ID })
			for member := range r.members {
				member.deliver(frame)
			}
		}
		return
	}
	for _, uid := range []uint64{m.SenderID, m.RecipientID} {
		if c := h.clients[uid]; c != nil {
			c.deliver(frame)
		}
	}
}
