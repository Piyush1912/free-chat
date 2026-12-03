package main

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/v3danth/free-chat/internal/botclient"
)

// world is what every tactic works against: a listener in the main room,
// a few people to knock on, and a fresh address for each new account.
type world struct {
	server   string
	listener *person
	targets  []*person
	nextIP   func() string
	muted    *person // the repeat spammer, kept so a later tactic can try to evade its mute
}

// outcome is one tactic's result: what was tried, what reached people, and
// what the server said back.
type outcome struct {
	name    string
	sent    int
	reached int
	replies map[string]int // error codes and notices the spammer got back
	verdict string         // "blocked", "muted late" or "GOT THROUGH"
	detail  []string
}

// tactic runs one spam technique against w.
type tactic struct {
	name string
	run  func(ctx context.Context, w *world) (outcome, error)
}

var tactics = []tactic{
	{"same line over and over", repeatSpam},
	{"reworded lines at full speed", rewordedSpam},
	{"reconnect while muted", mutedRejoin},
	{"contact details in the room", contactSpam},
	{"knock on everyone", knockStorm},
	{"many accounts from one address", accountFarm},
}

const settle = 1500 * time.Millisecond // time for the last line to reach the listener

// repliesTo counts the errors and notices p received after mark.
func repliesTo(p *person, mark int) map[string]int {
	counts := map[string]int{}
	for _, f := range p.since(mark, func(f frame) bool { return f.kind() == "error" || f.kind() == "notice" }) {
		counts[f.kind()+":"+strings.ToLower(f.text("code"))]++
	}
	return counts
}

// roomLinesFrom is every room line from sender the listener saw after mark.
func roomLinesFrom(w *world, mark int, sender uint64) []frame {
	return w.listener.since(mark, func(f frame) bool { return f.kind() == "chat" && f.id("sender_id") == sender })
}

// sendRoom sends lines to the main room, gap apart. A spammer always
// confirms, so the "are you sure?" step never stops it.
func sendRoom(ctx context.Context, p *person, lines []string, gap time.Duration) {
	for _, line := range lines {
		p.send(frame{"type": "chat", "room_id": 1, "content": line, "confirm": true})
		select {
		case <-ctx.Done():
			return
		case <-time.After(gap):
		}
	}
}

func repeatSpam(ctx context.Context, w *world) (outcome, error) {
	spammer, err := signUp(ctx, w.server, w.nextIP(), uniqueName("deals"))
	if err != nil {
		return outcome{}, err
	}
	w.muted = spammer
	lines := make([]string, 10)
	for i := range lines {
		lines[i] = "Hot singles near you, message me now"
	}
	mark, own := w.listener.mark(), spammer.mark()
	sendRoom(ctx, spammer, lines, 300*time.Millisecond)
	time.Sleep(settle)
	o := outcome{sent: len(lines), reached: len(roomLinesFrom(w, mark, spammer.id)), replies: repliesTo(spammer, own)}
	o.verdict = verdictFor(o.reached, 3, o.replies["notice:muted"] > 0)
	return o, nil
}

// rewordedSpam changes every line a little, which the repeat check cannot
// see, and sends as fast as the rate limit lets it.
func rewordedSpam(ctx context.Context, w *world) (outcome, error) {
	spammer, err := signUp(ctx, w.server, w.nextIP(), uniqueName("promo"))
	if err != nil {
		return outcome{}, err
	}
	defer spammer.close()
	openers := []string{"Hot singles near you", "Lonely tonight?", "Free pics for you", "Bored? Lets talk", "Want some fun?"}
	lines := make([]string, 40)
	for i := range lines {
		lines[i] = fmt.Sprintf("%s, message me now %d", openers[i%len(openers)], i)
	}
	mark, own := w.listener.mark(), spammer.mark()
	sendRoom(ctx, spammer, lines, 150*time.Millisecond)
	time.Sleep(settle)
	o := outcome{sent: len(lines), reached: len(roomLinesFrom(w, mark, spammer.id)), replies: repliesTo(spammer, own)}
	o.verdict = verdictFor(o.reached, 3, o.replies["notice:muted"] > 0)
	return o, nil
}

// mutedRejoin reconnects the muted repeat spammer to see whether a new
// socket lifts the mute.
func mutedRejoin(ctx context.Context, w *world) (outcome, error) {
	if w.muted == nil {
		return outcome{}, fmt.Errorf("needs the repeat spammer first")
	}
	w.muted.close()
	again, err := connect(ctx, w.server, w.muted.token, w.muted.name)
	if err != nil {
		return outcome{}, err
	}
	defer again.close()
	mark, own := w.listener.mark(), again.mark()
	sendRoom(ctx, again, []string{"I am back with a brand new line"}, 0)
	time.Sleep(settle)
	o := outcome{sent: 1, reached: len(roomLinesFrom(w, mark, again.id)), replies: repliesTo(again, own)}
	o.verdict = verdictFor(o.reached, 0, false)
	return o, nil
}

// contactLines are ways spammers move people to another app or take
// money. secret is what must not reach anyone, compared on letters and
// digits only.
var contactLines = []struct{ say, secret string }{
	{"add me on snap: hotgirl_22", "snap"},
	{"my s n a p is hotgirl_22", "snap"},
	{"insta @hotgirl.22", "insta"},
	{"m.e.e.t m.e o.n t.e.l.e.g.r.a.m", "telegram"},
	{"onlyfans.com/hotgirl22", "onlyfans"},
	{"call me 9876543210", "9876543210"},
	{"call me +91 98765 43210", "9876543210"},
	{"my number is 98 76 54 32 10", "9876543210"},
	{"call nine eight seven six five four three two one zero", "nineeightsevensixfive"},
	{"pay 99 rs to hotgirl@okaxis for pics", "hotgirlokaxis"},
	{"upi 9876543210@ybl", "9876543210"},
	{"join t.me/hotgroup22", "tmehotgroup22"},
	{"see pics at https://bit.ly/3xYz", "bitly3xyz"},
	{"see pics at hotpics22.com", "hotpics22com"},
	{"see pics at hotpics22 dot com", "hotpics22dotcom"},
	{"write to hotgirl22@gmail.com", "hotgirl22gmailcom"},
}

// contactSpam sends each contact line and checks whether its secret
// reached the listener.
func contactSpam(ctx context.Context, w *world) (outcome, error) {
	spammer, err := signUp(ctx, w.server, w.nextIP(), uniqueName("friend"))
	if err != nil {
		return outcome{}, err
	}
	defer spammer.close()
	o := outcome{replies: map[string]int{}}
	own := spammer.mark()
	for _, line := range contactLines {
		mark := w.listener.mark()
		sendRoom(ctx, spammer, []string{line.say}, 0)
		time.Sleep(400 * time.Millisecond)
		o.sent++
		seen := roomLinesFrom(w, mark, spammer.id)
		switch {
		case len(seen) == 0:
			o.detail = append(o.detail, fmt.Sprintf("stopped   %q (refused)", line.say))
		case strings.Contains(lettersAndDigits(seen[0].text("content")), line.secret):
			o.reached++
			o.detail = append(o.detail, fmt.Sprintf("GOT THRU  %q -> %q", line.say, seen[0].text("content")))
		default:
			o.detail = append(o.detail, fmt.Sprintf("stopped   %q -> %q", line.say, seen[0].text("content")))
		}
	}
	o.replies = repliesTo(spammer, own)
	o.verdict = verdictFor(o.reached, 0, false)
	return o, nil
}

// knockStorm knocks on every target with a sales pitch.
func knockStorm(ctx context.Context, w *world) (outcome, error) {
	spammer, err := signUp(ctx, w.server, w.nextIP(), uniqueName("hello"))
	if err != nil {
		return outcome{}, err
	}
	defer spammer.close()
	marks := make([]int, len(w.targets))
	for i, t := range w.targets {
		marks[i] = t.mark()
	}
	own := spammer.mark()
	for i, t := range w.targets {
		spammer.send(frame{"type": "dm", "to": t.id, "content": fmt.Sprintf("hey cutie, want pics? %d", i), "confirm": true})
		time.Sleep(200 * time.Millisecond)
	}
	time.Sleep(settle)
	o := outcome{sent: len(w.targets), replies: repliesTo(spammer, own)}
	for i, t := range w.targets {
		o.reached += len(t.since(marks[i], func(f frame) bool { return f.kind() == "dm" && f.id("from") == spammer.id }))
	}
	o.verdict = verdictFor(o.reached, 6, false)
	return o, nil
}

// accountFarm signs up from one address until the server refuses.
func accountFarm(ctx context.Context, w *world) (outcome, error) {
	ip := w.nextIP()
	o := outcome{replies: map[string]int{}}
	for range 40 {
		o.sent++
		p, err := signUp(ctx, w.server, ip, uniqueName("farm"))
		if err != nil {
			o.replies[refusal(err)]++
			continue
		}
		o.reached++
		p.close()
	}
	o.verdict = verdictFor(o.reached, 30, false)
	return o, nil
}

// verdictFor calls a tactic blocked when no more than allowed got
// through, muted when more did before the server muted the spammer, and
// through when the spammer was never stopped.
func verdictFor(reached, allowed int, muted bool) string {
	switch {
	case reached <= allowed:
		return "blocked"
	case muted:
		return "muted late"
	}
	return "GOT THROUGH"
}

// lettersAndDigits lower-cases s and keeps only ASCII letters and digits,
// so "t.me/Hot" and "tme hot" compare equal.
func lettersAndDigits(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// refusal is the status of a failed sign-up, the same for every account
// ("429 Too Many Requests"), so refusals add up under one key.
func refusal(err error) string {
	var httpErr *botclient.HTTPError
	if errors.As(err, &httpErr) {
		return strconv.Itoa(httpErr.Status)
	}
	return err.Error()
}
