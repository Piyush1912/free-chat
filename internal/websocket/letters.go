package websocket

import (
	"context"
	"time"

	"github.com/v3danth/free-chat/internal/letters"
	"github.com/v3danth/free-chat/internal/user"
)

// sendLetter stores a letter that arrives LetterDelay later. Letters need
// an open chat, so nobody can be written to by a stranger, and both sides
// must be members, whose ids outlive a visit.
func (h *Hub) sendLetter(c *Client, cmd letterCmd) error {
	h.mu.RLock()
	peer, _, err := h.openPeerLocked(c, cmd.to)
	members := err == nil && c.user.Kind == user.KindMember && peer.user.Kind == user.KindMember
	h.mu.RUnlock()
	switch {
	case err != nil:
		return err
	case !members:
		return errLetterKinds
	}

	out, err := h.prepare(c, cmd.content, 0, cmd.confirm, destination{user: cmd.to})
	if err != nil {
		return err
	}
	l := letters.Letter{ID: h.IDs.Next(), SenderID: c.id(), RecipientID: cmd.to, SenderName: out.name,
		Body: out.body, DeliverAt: time.Now().Add(h.LetterDelay)}
	if err := h.withDB(func(ctx context.Context) error { return h.Letters.Send(ctx, l) }); err != nil {
		return err
	}
	c.deliver(encode(letterSentEvent{Type: "letter_sent", To: cmd.to, DeliverAt: l.DeliverAt.Unix()}))
	return nil
}

// DeliverLetter hands a due letter to its recipient if they are online. A
// letter between people who have since blocked each other is dropped.
func (h *Hub) DeliverLetter(l letters.Letter) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	c, online := h.clients[l.RecipientID]
	if !online {
		return false
	}
	if _, blocked := c.blocked[l.SenderID]; !blocked {
		c.deliver(encode(letterEvent{Type: "letter", ID: l.ID, From: l.SenderID, Name: l.SenderName,
			Content: l.Body, SentAt: l.SentAt().Unix()}))
	}
	return true
}
