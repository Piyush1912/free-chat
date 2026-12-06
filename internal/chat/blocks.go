package chat

import (
	"context"
	"encoding/json"

	"github.com/v3danth/free-chat/internal/karma"
)

// block is mutual and silent: each side simply disappears for the other.
func (h *Hub) block(c *Client, target uint64) error {
	if target == c.id() {
		return errSelf
	}
	var added bool
	if err := h.withDB(func(ctx context.Context) (err error) {
		added, err = h.Blocks.Add(ctx, c.id(), target)
		return err
	}); err != nil {
		return err
	}
	if added { // a repeat block, or block-unblock-block, must not pile up (karma counts distinct blockers)
		h.karmaBy(target, karma.BlockedBy, c.id())
	}

	k := pairOf(c.id(), target)
	h.mu.Lock()
	c.blocked[target] = struct{}{}
	peer := h.clients[target]
	if peer != nil {
		peer.blocked[c.id()] = struct{}{}
	}
	_, hadDoor := h.doors[k]
	delete(h.doors, k)
	h.forgetEndedLocked(c.id(), target)
	h.mu.Unlock()

	c.deliver(presenceFrame("leave", target, nil))
	if peer != nil {
		// A leave alone now means "away for a moment", so their chat is
		// ended the way a real leave ends it, and the block stays silent.
		if hadDoor {
			peer.deliver(encode(doorClosedEvent{Type: "door_closed", With: c.id(), Reason: "left"}))
		}
		peer.deliver(presenceFrame("leave", c.id(), nil))
	}
	return nil
}

func (h *Hub) unblock(c *Client, target uint64) error {
	var mine, theirs map[uint64]struct{}
	err := h.withDB(func(ctx context.Context) (err error) {
		if err = h.Blocks.Remove(ctx, c.id(), target); err != nil {
			return err
		}
		if mine, err = h.Blocks.Between(ctx, c.id()); err != nil {
			return err
		}
		theirs, err = h.Blocks.Between(ctx, target)
		return err
	})
	if err != nil {
		return err
	}

	h.mu.Lock()
	c.blocked = mine
	peer := h.clients[target]
	var visible bool
	var cCard, pCard json.RawMessage
	if peer != nil {
		peer.blocked = theirs
		visible = !blockedLocked(c, peer)
		cCard, pCard = c.compact, peer.compact
	}
	h.mu.Unlock()

	if visible {
		c.deliver(presenceFrame("join", target, pCard))
		peer.deliver(presenceFrame("join", c.id(), cCard))
	}
	return nil
}

func blockedLocked(a, b *Client) bool {
	// Most people block nobody: two length checks skip two map lookups on
	// every member of every room line (4% of the CPU at 10,000 people).
	if len(a.blocked) == 0 && len(b.blocked) == 0 {
		return false
	}
	_, ab := a.blocked[b.id()]
	_, ba := b.blocked[a.id()]
	return ab || ba
}
