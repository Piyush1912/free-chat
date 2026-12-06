package chat

import (
	"context"
	"hash/maphash"
	"log/slog"
	"math/bits"
	"slices"
	"strings"
	"time"

	"github.com/v3danth/free-chat/internal/filter"
	"github.com/v3danth/free-chat/internal/karma"
	"github.com/v3danth/free-chat/internal/media"
	"github.com/v3danth/free-chat/internal/text"
)

// Sending the same line over and over is spam: after repeatLimit copies
// within repeatWindow of each other, the sender is muted for spamMute. A
// long line (a sales pitch) counts as a copy of any of the sender's last
// repeatMemory lines with the same words, numbers aside, so rewording it
// a little or rotating a few pitches does not get past (cmd/spambot sent
// 30 a minute that way). A short line ("lol", "haha") only counts while
// it is said again in a row, as people say those often.
const (
	repeatLimit  = 3
	repeatWindow = 2 * time.Minute
	spamMute     = 10 * time.Minute
	repeatMemory = 60 // the most lines the default rate limit lets through in repeatWindow
	pitchLen     = 16 // bytes of shape from which a line is a pitch
)

// Links are refused with a warning; the linkStrikes-th within spamMute
// mutes the sender.
const linkStrikes = 3

// sentLine is one recent line: a 64-bit hash of where it went and its
// shape (lineHash), and when, in Unix milliseconds. Sixteen bytes rather
// than the shape string and a time.Time (about 90), so the 60 lines kept
// for someone chatting fast cost about 1 KB. Two different lines share a
// hash about once in 2^64.
type sentLine struct {
	hash uint64
	atMS int64
}

// repeatRun is one sender's recent lines, newest last.
type repeatRun struct {
	recent []sentLine
}

// next is the run after a line with hash at now, and how many lines in
// the run, this one included, are copies of it. long says the line is a
// pitch (counted against every recent line) rather than a short word
// (counted only while repeated in a row).
func (r repeatRun) next(hash uint64, long bool, now time.Time) (repeatRun, int) {
	nowMS := now.UnixMilli()
	kept := make([]sentLine, 0, min(len(r.recent)+1, repeatMemory+1))
	for _, l := range r.recent {
		if nowMS-l.atMS < repeatWindow.Milliseconds() {
			kept = append(kept, l)
		}
	}
	copies := 1
	if long {
		for _, l := range kept {
			if l.hash == hash {
				copies++
			}
		}
	} else {
		for i := len(kept) - 1; i >= 0 && kept[i].hash == hash; i-- {
			copies++
		}
	}
	kept = append(kept, sentLine{hash: hash, atMS: nowMS})
	if len(kept) > repeatMemory {
		kept = kept[len(kept)-repeatMemory:]
	}
	return repeatRun{recent: kept}, copies
}

// isRecent reports whether the last line was sent within repeatWindow of
// now, so the run is still worth keeping over a reconnect.
func (r repeatRun) isRecent(now time.Time) bool {
	return len(r.recent) > 0 && now.UnixMilli()-r.recent[len(r.recent)-1].atMS < repeatWindow.Milliseconds()
}

// lineShape is what makes two lines the same pitch: their words, in
// lower case without punctuation or digits.
func lineShape(content string) string {
	return text.SingleSpaced(strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return ' '
		}
		return r
	}, filter.Normalize(content)))
}

// lineSeed keys lineHash; random per process, so nobody can craft
// colliding lines in advance.
var lineSeed = maphash.MakeSeed()

// lineHash is the hash of shape sent to: the same words to another room
// or person are a different line. The destination is folded in with
// multiply-and-rotate, so room 1 user 0 and room 0 user 1 differ.
func lineHash(to destination, shape string) uint64 {
	h := maphash.String(lineSeed, shape)
	h ^= to.room * 0x9E3779B97F4A7C15
	h ^= bits.RotateLeft64(to.user*0xC2B2AE3D27D4EB4F, 31)
	return h
}

// linkRun counts one sender's refused links within spamMute.
type linkRun struct {
	count int
	first time.Time
}

// next is the run after another refused link at now.
func (r linkRun) next(now time.Time) linkRun {
	if r.count == 0 || now.Sub(r.first) >= spamMute {
		return linkRun{count: 1, first: now}
	}
	return linkRun{count: r.count + 1, first: r.first}
}

// spamRecord is what a reconnect must not wipe: the sender's recent lines
// and refused links.
type spamRecord struct {
	lines   repeatRun
	links   linkRun
	pitches pitchRun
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
	case res.Link:
		h.karma(c.id(), karma.LinkRefused)
		if h.isLinkSpam(c) {
			h.muteForSpam(c, "You kept sending links to other websites")
			return prepared{}, errMuted
		}
		return prepared{}, errLink
	case res.Blocked:
		h.karma(c.id(), karma.LinkRefused)
		return prepared{}, errBlockedWords
	case !confirm && slices.Contains(res.Violations, filter.ViolationProhibited):
		return prepared{}, errReconsider
	}
	if h.isRepeatSpam(c, content, to) {
		h.muteForSpam(c, "You sent the same message over and over")
		return prepared{}, errMuted
	}
	if h.isPitchSpam(c, content, to) {
		h.muteForSpam(c, "You sent the same message to many people")
		return prepared{}, errMuted
	}
	if h.BurstLimiter != nil && !h.BurstLimiter.Allow(c.id()) || !h.Limiter.Allow(c.id()) {
		h.karma(c.id(), karma.RateLimited)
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

// isRepeatSpam adds content to c's recent lines to one destination and
// reports whether it is a copy past repeatLimit. A run that is muted is
// reset, so the next spell of repeats after the mute is counted afresh.
func (h *Hub) isRepeatSpam(c *Client, content string, to destination) bool {
	shape := lineShape(content)
	if shape == "" {
		return false // a photo, a GIF or only numbers
	}
	hash := lineHash(to, shape)
	h.mu.Lock()
	defer h.mu.Unlock()
	var copies int
	c.spam.lines, copies = c.spam.lines.next(hash, len(shape) >= pitchLen, time.Now())
	if copies <= repeatLimit {
		return false
	}
	c.spam.lines = repeatRun{}
	return true
}

// isLinkSpam counts a refused link from c and reports whether it is the
// linkStrikes-th within spamMute. The count starts again after a mute.
func (h *Hub) isLinkSpam(c *Client) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	c.spam.links = c.spam.links.next(time.Now())
	if c.spam.links.count < linkStrikes {
		return false
	}
	c.spam.links = linkRun{}
	return true
}

// spamMutes are how long each spam mute in a row lasts, with the words
// the notice uses. Spamming again within spamMemory of the last mute
// earns the next, longer one; after the last, each mute is a full day.
var spamMutes = []struct {
	length time.Duration
	words  string
}{
	{spamMute, "10 minutes"},
	{time.Hour, "1 hour"},
	{24 * time.Hour, "24 hours"},
}

const spamMemory = 24 * time.Hour

// spamStrikes is one person's run of spam mutes.
type spamStrikes struct {
	count int
	last  time.Time
}

// next is the run after another spam mute at now.
func (s spamStrikes) next(now time.Time) spamStrikes {
	if s.count == 0 || now.Sub(s.last) >= spamMemory {
		return spamStrikes{count: 1, last: now}
	}
	return spamStrikes{count: s.count + 1, last: now}
}

// muteIndex is which of spamMutes this run earns.
func (s spamStrikes) muteIndex() int { return min(s.count, len(spamMutes)) - 1 }

// muteForSpam mutes c, for longer each time they spam again within a day,
// and saves it, so reconnecting does not lift it. why starts the notice.
func (h *Hub) muteForSpam(c *Client, why string) {
	now := time.Now()
	h.mu.Lock()
	h.forgetOldSpamLocked(now)
	strikes := h.spamMuted[c.id()].next(now)
	h.spamMuted[c.id()] = strikes
	mute := spamMutes[strikes.muteIndex()]
	until := now.Add(mute.length)
	c.user.MutedUntil = &until
	h.mu.Unlock()
	if h.Mutes != nil {
		if err := h.withDB(func(ctx context.Context) error { return h.Mutes.SetMute(ctx, c.id(), &until) }); err != nil {
			slog.Warn("save spam mute", "user", c.id(), "err", err)
		}
	}
	slog.Info("muted for spam", "user", c.id(), "until", until, "strike", strikes.count)
	h.karma(c.id(), karma.SpamMuted)
	c.deliver(noticeFrame("muted", why+", so you are muted for "+mute.words+".", until))
}

// forgetOldSpamLocked drops runs older than spamMemory once the map grows,
// so it holds only the last day's spammers. The caller holds h.mu.
func (h *Hub) forgetOldSpamLocked(now time.Time) {
	if len(h.spamMuted) < 1024 {
		return
	}
	for uid, s := range h.spamMuted {
		if now.Sub(s.last) >= spamMemory {
			delete(h.spamMuted, uid)
		}
	}
}
