package chat

import (
	"context"
	"errors"
	"time"

	"github.com/v3danth/free-chat/internal/letters"
	"github.com/v3danth/free-chat/internal/user"
)

// sendLetter stores a letter that arrives LetterDelay later. Letters need
// an open chat, or one that ended less than letterWindow ago, so nobody
// can be written to by a stranger, and both sides must be members, whose
// ids outlive a visit.
func (h *Hub) sendLetter(c *Client, cmd letterCmd) error {
	h.mu.RLock()
	err := h.letterRefusalLocked(c, cmd.to, time.Now())
	h.mu.RUnlock()
	if err != nil {
		return err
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

// letterRefusalLocked is why c may not write a letter to target now, or
// nil when it may. The caller holds h.mu.
func (h *Hub) letterRefusalLocked(c *Client, target uint64, now time.Time) error {
	peer, _, err := h.openPeerLocked(c, target)
	switch {
	case err == nil && !canExchangeLetters(c.user, peer.user):
		return errLetterKinds
	case err == nil:
		return nil
	case errors.Is(err, errNotOpen) && c.user.Kind != user.KindMember:
		return errLetterKinds
	case errors.Is(err, errNotOpen) && h.mayLetterAfterLocked(c, target, now):
		return nil // the note exists only between members (recordEndedLocked)
	}
	return err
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
