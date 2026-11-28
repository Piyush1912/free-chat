package websocket

import (
	"context"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/v3danth/free-chat/internal/filter"
	"github.com/v3danth/free-chat/internal/media"
	"github.com/v3danth/free-chat/internal/text"
)

// Sending the same line over and over is spam: after repeatLimit copies
// within repeatWindow of each other, the sender is muted for spamMute.
const (
	repeatLimit  = 3
	repeatWindow = 2 * time.Minute
	spamMute     = 10 * time.Minute
)

// repeatRun is one sender's run of identical messages.
type repeatRun struct {
	body  string
	count int
	last  time.Time
}

// next is the run after a message with body (already normalized) at now.
func (r repeatRun) next(body string, now time.Time) repeatRun {
	if body == r.body && now.Sub(r.last) < repeatWindow {
		return repeatRun{body: body, count: r.count + 1, last: now}
	}
	return repeatRun{body: body, count: 1, last: now}
}

type prepared struct {
	name     string
	body     string
	filtered bool
	att      media.Attachment
}

// destination names where a message goes, for counting repeats per
// conversation: "hi" to four people is greeting (and knocks have their
// own limit), "hi" four times to one room is spam.
type destination struct {
	room, user uint64
	isClose    bool // a private chat where both chose to get closer
}

// prepare runs every check a message needs before it can be sent: control
// characters dropped (text.Clean), mute, word filter, repeat spam, rate
// limit, and image ownership. The filter runs before the rate limit so
// being asked to reconsider never costs a message. A close chat is the one place other apps may be named.
func (h *Hub) prepare(c *Client, content string, mediaID uint64, confirm bool, to destination) (prepared, error) {
	content = text.Clean(content)
	if mediaID == 0 && strings.TrimSpace(content) == "" {
		return prepared{}, errEmpty // nothing but control characters
	}
	h.mu.RLock()
	name, muted := c.user.Profile.Name, c.user.MutedUntil
	h.mu.RUnlock()

	if muted != nil && time.Now().Before(*muted) {
		return prepared{}, errMuted
	}
	words := h.Filter.Load()
	var res filter.Result
	if to.isClose {
		res = words.ApplyClose(content)
	} else {
		res = words.Apply(content)
	}
	switch {
	case res.Blocked:
		return prepared{}, errBlockedWords
	case !confirm && slices.Contains(res.Violations, filter.ViolationProhibited):
		return prepared{}, errReconsider
	}
	if h.isRepeatSpam(c, content, to) {
		h.muteForSpam(c)
		return prepared{}, errMuted
	}
	if !h.Limiter.Allow(c.id()) {
		return prepared{}, errRateLimited
	}
	out := prepared{name: name, body: res.Content, filtered: res.Filtered}
	if mediaID != 0 {
		err := h.withDB(func(ctx context.Context) (err error) {
			out.att, err = h.Media.Attach(ctx, mediaID, c.id())
			return err
		})
		if err != nil {
			return prepared{}, err
		}
	}
	return out, nil
}

// isRepeatSpam adds content to c's run of identical lines to one
// destination (ignoring case and punctuation) and reports whether the run
// has passed repeatLimit. A run that has is reset, so the next spell of
// repeats after the mute is counted afresh.
func (h *Hub) isRepeatSpam(c *Client, content string, to destination) bool {
	line := filter.Normalize(content)
	if line == "" {
		return false // a photo or GIF on its own
	}
	body := strconv.FormatUint(to.room, 10) + ":" + strconv.FormatUint(to.user, 10) + ":" + line
	h.mu.Lock()
	defer h.mu.Unlock()
	c.repeats = c.repeats.next(body, time.Now())
	if c.repeats.count <= repeatLimit {
		return false
	}
	c.repeats = repeatRun{}
	return true
}

// muteForSpam mutes c for spamMute and saves it, so reconnecting does not
// lift it.
func (h *Hub) muteForSpam(c *Client) {
	until := time.Now().Add(spamMute)
	h.mu.Lock()
	c.user.MutedUntil = &until
	h.mu.Unlock()
	if h.Mutes != nil {
		if err := h.withDB(func(ctx context.Context) error { return h.Mutes.SetMute(ctx, c.id(), &until) }); err != nil {
			slog.Warn("save spam mute", "user", c.id(), "err", err)
		}
	}
	slog.Info("muted for repeat spam", "user", c.id(), "until", until)
	c.deliver(noticeFrame("muted", "You sent the same message over and over, so you are muted for 10 minutes.", until))
}
