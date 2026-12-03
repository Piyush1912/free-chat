package chat

import (
	"slices"
	"time"

	"github.com/v3danth/free-chat/internal/id"
	"github.com/v3danth/free-chat/internal/media"
	"github.com/v3danth/free-chat/internal/mediapath"
	"github.com/v3danth/free-chat/internal/message"
	"github.com/v3danth/free-chat/internal/user"
)

// entryEvent is a stored room message as it is replayed to joiners.
func (h *Hub) entryEvent(e message.Entry) chatEvent {
	var att media.Attachment
	if e.MediaKey != "" {
		att = media.AttachmentOf(e.MediaID, e.MediaKey, e.MediaDurationMS)
	}
	return roomEvent(e.Message, h.roomImage(e.Message, att), false)
}

// roomImage names a room message's image for anyone signed in.
func (h *Hub) roomImage(m message.Message, att media.Attachment) *imageView {
	if att.ID == 0 {
		return nil
	}
	return imageOf(att, h.Tickets.ForRoom(att.ID, m.ID, m.RoomID, m.ViewOnce, id.Time(m.ID)), m.ViewOnce)
}

// pairImage names a private message's image for its two people only.
func (h *Hub) pairImage(m message.Message, att media.Attachment) *imageView {
	if att.ID == 0 {
		return nil
	}
	return imageOf(att, h.Tickets.ForPair(att.ID, m.ID, m.SenderID, m.RecipientID, m.ViewOnce, id.Time(m.ID)), m.ViewOnce)
}

// photoFor is u's profile photo as only viewer may open it; empty when u
// has none.
func (h *Hub) photoFor(u user.User, viewer uint64) string {
	if u.PhotoID == nil {
		return ""
	}
	return mediapath.TicketURL(h.Tickets.ForPerson(*u.PhotoID, viewer, time.Now()), mediapath.Full)
}

// Viewed tells a sender that viewer opened their view-once image, and the
// viewer's own tabs that it is spent.
func (h *Hub) Viewed(owner, messageID, viewer uint64) {
	frame := encode(viewedEvent{Type: "viewed", MessageID: messageID, By: viewer})
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, who := range []uint64{owner, viewer} {
		if c, ok := h.clients[who]; ok {
			c.deliver(frame)
		}
	}
}

// Captured tells a sender that viewer may have taken a screenshot of
// their image.
func (h *Hub) Captured(owner, messageID, viewer uint64) {
	frame := encode(viewedEvent{Type: "captured", MessageID: messageID, By: viewer})
	h.mu.RLock()
	defer h.mu.RUnlock()
	if c, ok := h.clients[owner]; ok {
		c.deliver(frame)
	}
}

// RemoveMedia removes every room message showing the image and clears it
// from any live profile card.
func (h *Hub) RemoveMedia(mediaID uint64) {
	h.mu.Lock()
	for _, r := range h.rooms {
		var gone []uint64
		r.recent = slices.DeleteFunc(r.recent, func(ev chatEvent) bool {
			if ev.mediaID == mediaID {
				gone = append(gone, ev.ID)
				return true
			}
			return false
		})
		for _, mid := range gone {
			frame := encode(removedEvent{Type: "removed", MessageID: mid})
			for member := range r.members {
				member.deliver(frame)
			}
		}
	}
	var changed []*Client
	for _, c := range h.clients {
		if c.user.PhotoID != nil && *c.user.PhotoID == mediaID {
			c.user.PhotoID, c.user.PhotoKey = nil, nil
			c.refreshCardLocked()
			h.peopleChangedLocked()
			changed = append(changed, c)
		}
	}
	h.mu.Unlock()

	for _, c := range changed {
		h.publishCard(c)
	}
}
