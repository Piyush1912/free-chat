package websocket

import (
	"slices"

	"github.com/v3danth/free-chat/internal/message"
)

type room struct {
	id      uint64
	name    string
	members map[*Client]struct{}
	recent  []chatEvent // oldest first, at most HistoryLimit
}

func (r *room) push(ev chatEvent, limit int) {
	if limit <= 0 {
		return
	}
	if len(r.recent) == limit {
		r.recent = slices.Delete(r.recent, 0, 1)
	}
	r.recent = append(r.recent, ev)
}

func (h *Hub) join(c *Client, rid uint64) error {
	h.mu.Lock()
	r, ok := h.rooms[rid]
	if !ok {
		h.mu.Unlock()
		return errNoRoom
	}
	r.members[c] = struct{}{}
	c.rooms[rid] = struct{}{}
	history := make([]chatEvent, 0, len(r.recent))
	for _, ev := range r.recent {
		if _, hidden := c.blocked[ev.SenderID]; !hidden {
			history = append(history, ev)
		}
	}
	h.mu.Unlock()

	c.deliver(historyFrame(rid, history))
	return nil
}

func (h *Hub) sendRoom(c *Client, cmd roomSendCmd) error {
	h.mu.RLock()
	_, member := c.rooms[cmd.room]
	h.mu.RUnlock()
	if !member {
		return errNotInRoom
	}

	out, err := h.prepare(c, cmd.content, cmd.mediaID, cmd.confirm, destination{room: cmd.room})
	if err != nil {
		return err
	}
	m := message.NewRoom(h.IDs.Next(), cmd.room, c.id(), out.name, out.body, out.att.ID)
	m.ViewOnce = cmd.once
	ev := roomEvent(m, h.roomImage(m, out.att), out.filtered)
	frame := encode(ev)

	h.mu.Lock()
	if r, ok := h.rooms[cmd.room]; ok {
		r.push(ev, h.HistoryLimit)
		for member := range r.members {
			if !blockedLocked(member, c) {
				member.deliver(frame)
			}
		}
	}
	h.mu.Unlock()

	h.store(m)
	return nil
}
