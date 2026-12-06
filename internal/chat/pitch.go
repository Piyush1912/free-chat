package chat

import (
	"time"

	"github.com/v3danth/free-chat/internal/karma"
)

// The same long message (a pitch) to many different people in private is
// how scams and paid-service ads spread. Per-conversation repeats do not
// catch it: each person gets it once. Pasting one friendly intro into a
// few knocks is normal, so the first step only costs karma, which
// moderators see on the person's trust score; only a wide spread mutes.
const (
	pitchWindow = 30 * time.Minute
	pitchFlag   = 5  // different people: karma.PitchSpread
	pitchMute   = 10 // different people: muted for spam (knocks allow 6 per 10 minutes, so 20 minutes at least)
	pitchMemory = 64 // private pitches kept per sender
)

// pitchSend is one private pitch: the hash of its words (not where it
// went), who got it, and when.
type pitchSend struct {
	shape uint64
	to    uint64
	atMS  int64
}

// pitchRun is a sender's recent private pitches, oldest first. flagged
// says this spell already cost karma, so it is charged once.
type pitchRun struct {
	sends   []pitchSend
	flagged bool
}

// next is the run after sending a pitch with shape to user at now, and
// how many different people got that pitch within pitchWindow.
func (r pitchRun) next(shape, to uint64, now time.Time) (pitchRun, int) {
	nowMS := now.UnixMilli()
	kept := make([]pitchSend, 0, min(len(r.sends)+1, pitchMemory))
	for _, s := range r.sends {
		if nowMS-s.atMS < pitchWindow.Milliseconds() {
			kept = append(kept, s)
		}
	}
	if len(kept) == pitchMemory {
		kept = kept[1:]
	}
	kept = append(kept, pitchSend{shape: shape, to: to, atMS: nowMS})
	people := make(map[uint64]struct{}, pitchMute)
	for _, s := range kept {
		if s.shape == shape {
			people[s.to] = struct{}{}
		}
	}
	return pitchRun{sends: kept, flagged: r.flagged}, len(people)
}

// isPitchSpam records a private message from c and reports whether its
// words reached pitchMute people; at pitchFlag it costs karma once. Short
// lines ("hi", "hey there") never count.
func (h *Hub) isPitchSpam(c *Client, content string, to destination) bool {
	if to.user == 0 {
		return false
	}
	shape := lineShape(content)
	if len(shape) < pitchLen {
		return false
	}
	words := lineHash(destination{}, shape)
	h.mu.Lock()
	run, people := c.spam.pitches.next(words, to.user, time.Now())
	flag := people >= pitchFlag && !run.flagged
	if flag {
		run.flagged = true
	}
	mute := people >= pitchMute
	if mute {
		run = pitchRun{}
	}
	c.spam.pitches = run
	h.mu.Unlock()
	if flag {
		h.karma(c.id(), karma.PitchSpread)
	}
	return mute
}
