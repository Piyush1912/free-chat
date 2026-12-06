// Package karma keeps a trust score for each person from what they do:
// good behaviour raises it, spam and abuse lower it (docs/requirements.md
// item 1). The score is a sum of recent events, each worth the points in
// Rules, so changing the rules changes every score at once, with no
// migration.
//
// This is the skeleton: the events are recorded where they happen, but the
// numbers in Rules are placeholders until the product rules are set, and
// nothing acts on the score yet except the moderators' desk.
package karma

import "time"

// Event is something a person did that says how trustworthy they are.
type Event string

// The events. Positive ones first, then negative ones.
const (
	TimeOnline     Event = "time_online"     // ten minutes in the room
	KnockAnswered  Event = "knock_answered"  // someone answered their knock
	LongChat       Event = "long_chat"       // a private chat where both wrote many lines
	GotCloser      Event = "got_closer"      // both chose to get closer
	PromiseKept    Event = "promise_kept"    // came back after "see you tomorrow"
	PhotoSet       Event = "photo_set"       // set a profile photo
	ImageShared    Event = "image_shared"    // sent a photo or voice note
	ReportUpheld   Event = "report_upheld"   // a moderator acted on their report
	ReportDropped  Event = "report_dropped"  // a moderator dismissed their report
	ReportedUpheld Event = "reported_upheld" // a report against them was acted on
	SpamMuted      Event = "spam_muted"      // muted for repeats or links
	LinkRefused    Event = "link_refused"    // a message refused for a link or blocked words
	PitchSpread    Event = "pitch_spread"    // the same long message to many people in private
	BlockedBy      Event = "blocked_by"      // someone blocked them
	KnockDeclined  Event = "knock_declined"  // someone declined their knock
	RateLimited    Event = "rate_limited"    // sending faster than a person can
	Kicked         Event = "kicked"          // a moderator kicked them
	Banned         Event = "banned"          // banned, by a moderator or by device
)

// Rule is what one event is worth: Points each time, at most DailyCap
// times a day (0: no cap). Caps stop farming: chatting all day must not
// outweigh one upheld report.
//
// A Distinct rule counts people, not events: each actor (who caused it)
// counts once in the whole Window, at most DailyCap people. "Someone
// blocked them" is one: otherwise one person blocking, unblocking and
// blocking again could sink anyone's score alone.
type Rule struct {
	Points   int
	DailyCap int
	Distinct bool
	Why      string // shown to moderators beside the score
}

// Rules are PLACEHOLDERS. The real numbers are a product decision; they are
// here only so the skeleton runs end to end. Change them freely: scores
// are computed from events each time, so a change applies to everyone.
var Rules = map[Event]Rule{
	TimeOnline:     {Points: 1, DailyCap: 12, Why: "time in the room"},
	KnockAnswered:  {Points: 2, DailyCap: 5, Why: "a knock was answered"},
	LongChat:       {Points: 5, DailyCap: 3, Why: "a long conversation"},
	GotCloser:      {Points: 5, DailyCap: 3, Why: "got closer with someone"},
	PromiseKept:    {Points: 3, DailyCap: 2, Why: "came back as promised"},
	PhotoSet:       {Points: 5, DailyCap: 1, Why: "has a profile photo"},
	ImageShared:    {Points: 1, DailyCap: 3, Why: "shared a photo or voice note"},
	ReportUpheld:   {Points: 5, DailyCap: 3, Why: "a report they made was upheld"},
	ReportDropped:  {Points: -1, DailyCap: 5, Why: "a report they made was dismissed"},
	ReportedUpheld: {Points: -20, Why: "a report against them was upheld"},
	SpamMuted:      {Points: -15, Why: "muted for spam"},
	LinkRefused:    {Points: -2, DailyCap: 10, Why: "tried to send a link or blocked words"},
	PitchSpread:    {Points: -10, DailyCap: 3, Why: "sent the same long message to many people"},
	BlockedBy:      {Points: -3, DailyCap: 10, Distinct: true, Why: "someone blocked them"},
	KnockDeclined:  {Points: -1, DailyCap: 10, Why: "a knock was declined"},
	RateLimited:    {Points: -1, DailyCap: 10, Why: "sent faster than a person can"},
	Kicked:         {Points: -25, Why: "kicked by a moderator"},
	Banned:         {Points: -100, Why: "banned"},
}

// Window is how far back events count: old behaviour fades, so a person
// can recover. A placeholder like Rules.
const Window = 30 * 24 * time.Hour

// Band is a coarse level from a score, for whatever acts on karma later
// (a separate pool, looser limits, reports that count more).
type Band string

const (
	BandLow     Band = "low"
	BandNormal  Band = "normal"
	BandTrusted Band = "trusted"
)

// BandOf is score's band. The thresholds are placeholders like Rules.
func BandOf(score int) Band {
	switch {
	case score <= -20:
		return BandLow
	case score >= 50:
		return BandTrusted
	}
	return BandNormal
}
