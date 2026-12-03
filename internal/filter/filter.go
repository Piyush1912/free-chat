// Package filter is a pure content filter. A Filter is immutable after New;
// Live holds the current one so moderators can swap it atomically while
// messages are being filtered concurrently.
package filter

import (
	"bytes"
	"strings"
	"sync/atomic"
	"unicode"
	"unicode/utf8"

	"github.com/v3danth/free-chat/internal/text"
)

type Action string

const (
	Mask  Action = "mask"  // replace the word with its first letter and '*'s
	Block Action = "block" // reject the whole message
)

type Rule struct {
	Word   string
	Action Action
}

const (
	ViolationTooLong    = "message exceeds maximum length"
	ViolationProhibited = "contains prohibited content"
	ViolationBlocked    = "contains blocked content"
	ViolationLink       = "contains a link to another website"
)

type Result struct {
	Content    string
	Filtered   bool
	Blocked    bool
	Link       bool // refused for a web address; the sender is warned (HasLink)
	Violations []string
}

type Filter struct {
	maxLen int
	// words holds single-word rules (moderators' and slurs) by squeezed
	// skeleton; the rules under one key differ only in repeated letters.
	words   map[string][]wordRule
	phrases [][][]byte // multi-word rules, always Block: each word's skeleton
}

// wordRule is a rule's word in matching form (text.AppendSkeleton).
type wordRule struct {
	skeleton []byte
	action   Action
}

// Normalize is the canonical form of a rule: lower case, runs of anything
// that is not part of a word collapsed to one space. "Telegram.me" becomes
// "telegram me", which is a phrase.
func Normalize(s string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(s), notWord), " ")
}

// New builds a filter from the moderators' rules plus the built-in ones
// (builtin.go); a moderator's rule for a word replaces the built-in one.
func New(maxLen int, rules []Rule) Filter {
	f := Filter{maxLen: maxLen, words: make(map[string][]wordRule, len(rules)+len(slurs))}
	for _, w := range slurs {
		f.addWord(w, Block)
	}
	for _, r := range rules {
		switch words := strings.Fields(Normalize(r.Word)); len(words) {
		case 0:
		case 1:
			f.addWord(words[0], r.Action)
		default:
			f.phrases = append(f.phrases, skeletons(words))
		}
	}
	return f
}

// addWord adds or replaces the rule for word. New is its only caller: a
// Filter is never changed once built.
func (f Filter) addWord(word string, action Action) {
	skel := text.AppendSkeleton(nil, word)
	if len(skel) == 0 {
		return // only invisible characters
	}
	key := string(text.AppendSqueezed(nil, skel))
	rules := f.words[key]
	for i := range rules {
		if bytes.Equal(rules[i].skeleton, skel) {
			rules[i].action = action
			return
		}
	}
	f.words[key] = append(rules, wordRule{skeleton: skel, action: action})
}

func skeletons(words []string) [][]byte {
	out := make([][]byte, len(words))
	for i, w := range words {
		out[i] = text.AppendSkeleton(nil, w)
	}
	return out
}

// Apply filters a message for anyone who might see it: insults turn silly,
// slurs, blocked words and links refuse it, masked words are starred, and
// other apps' names, phone numbers, UPI IDs and emails are hidden.
func (f Filter) Apply(content string) Result { return f.apply(content, true) }

// ApplyClose filters a private message between two people who both chose
// to get closer: everything Apply does, except app names and contact
// details are left alone so they can swap them. Links are still refused.
func (f Filter) ApplyClose(content string) Result { return f.apply(content, false) }

func (f Filter) apply(content string, hideApps bool) Result {
	var violations []string

	if utf8.RuneCountInString(content) > f.maxLen {
		content = text.Truncate(content, f.maxLen)
		violations = append(violations, ViolationTooLong)
	}

	if HasLink(content) {
		return Result{Content: content, Filtered: true, Blocked: true, Link: true, Violations: append(violations, ViolationLink)}
	}
	out, masked, swapped, blocked := f.scan(content)
	switch {
	case blocked:
		return Result{Content: content, Filtered: true, Blocked: true, Violations: append(violations, ViolationBlocked)}
	case masked:
		violations = append(violations, ViolationProhibited)
	}
	hidden := false
	if hideApps {
		var apps, personal bool
		out, apps = hideContacts(out)
		out, personal = HidePersonal(out)
		hidden = apps || personal
	}
	return Result{Content: out, Filtered: len(violations) > 0 || swapped || hidden, Violations: violations}
}

// Screen adapts Apply to user.Screen for profile text.
func (f Filter) Screen(s string) (string, bool, bool) {
	r := f.Apply(s)
	return r.Content, r.Filtered && !r.Blocked, r.Blocked
}

// scan masks every Mask word as its first rune plus '*'s (e.g. "f***"),
// swaps playful words, leaves punctuation and spacing untouched, and
// reports any Block word or phrase. Words are compared by skeleton
// (text.AppendSkeleton), so hidden characters, look-alike letters, digits
// for letters and repeated letters do not get a word past, and neither
// does spelling it out letter by letter.
//
// It runs on every message, so it walks the string in place and builds
// output only once something changes: a clean line allocates nothing.
func (f Filter) scan(s string) (out string, masked, swapped, blocked bool) {
	var skelBuf [128]byte
	var b []byte // the output, made on the first change
	prev := 0
	for i := 0; ; {
		start, end := nextWord(s, i)
		if start == end {
			break
		}
		i = end
		word := s[start:end]
		skel := text.AppendSkeleton(skelBuf[:0], word)
		action, ruled := f.ruleFor(skel)
		if !ruled {
			action, ruled = f.ruleForTrimmed(word)
		}
		if action == Block || f.startsPhrase(s, end, skel) || f.startsSpelledBlock(s, end, skel) {
			return s, false, false, true
		}
		repl := ""
		if !ruled {
			repl = playful[string(skel)]
		}
		switch {
		case action == Mask:
			masked = true
			_, first := utf8.DecodeRuneInString(word)
			b = append(grow(b, len(s)), s[prev:start+first]...)
			b = append(b, strings.Repeat("*", utf8.RuneCountInString(word[first:]))...)
			prev = end
		case repl != "":
			swapped = true
			b = append(grow(b, len(s)), s[prev:start]...)
			b = append(b, matchCase(word, repl)...)
			prev = end
		}
	}
	if b == nil {
		return s, false, false, false
	}
	return string(append(b, s[prev:]...)), masked, swapped, false
}

// nextWord is the byte range of the first word at or after i; start ==
// end when there is none.
func nextWord(s string, i int) (start, end int) {
	for i < len(s) {
		r, size := utf8.DecodeRuneInString(s[i:])
		if !notWord(r) {
			break
		}
		i += size
	}
	start = i
	for i < len(s) {
		r, size := utf8.DecodeRuneInString(s[i:])
		if notWord(r) {
			break
		}
		i += size
	}
	return start, i
}

// ruleFor is the rule a word's skeleton matches, if any.
func (f Filter) ruleFor(skel []byte) (Action, bool) {
	var keyBuf [128]byte
	key := text.AppendSqueezed(keyBuf[:0], skel)
	for _, r := range f.words[string(key)] {
		if coversRuns(skel, r.skeleton) {
			return r.action, true
		}
	}
	return "", false
}

// ruleForTrimmed tries the word without the digits at its ends, so a rule
// cannot be dodged by tacking a number on ("scam123"). Digits inside a
// word are read as letters instead ("n1gger").
func (f Filter) ruleForTrimmed(word string) (Action, bool) {
	if !isASCIIDigit(rune(word[0])) && !isASCIIDigit(rune(word[len(word)-1])) {
		return "", false // most words: nothing to trim
	}
	trimmed := strings.TrimFunc(word, isASCIIDigit)
	if trimmed == "" {
		return "", false
	}
	var skelBuf [128]byte
	return f.ruleFor(text.AppendSkeleton(skelBuf[:0], trimmed))
}

func isASCIIDigit(r rune) bool { return '0' <= r && r <= '9' }

// coversRuns reports whether word spells rule with each letter repeated
// at least as often as in rule: "niggerrr" matches "nigger", but "niger"
// (a country) does not.
func coversRuns(word, rule []byte) bool {
	for len(word) > 0 && len(rule) > 0 {
		wr, wn, wsize := firstRun(word)
		rr, rn, rsize := firstRun(rule)
		if wr != rr || wn < rn {
			return false
		}
		word, rule = word[wsize:], rule[rsize:]
	}
	return len(word) == 0 && len(rule) == 0
}

// firstRun is the first rune of b, how many times it repeats, and how many
// bytes the run takes.
func firstRun(b []byte) (r rune, count, size int) {
	if c := b[0]; c < utf8.RuneSelf {
		for size < len(b) && b[size] == c {
			size++
		}
		return rune(c), size, size
	}
	r, n := utf8.DecodeRune(b)
	for size < len(b) && bytes.HasPrefix(b[size:], b[:n]) {
		count++
		size += n
	}
	return r, count, size
}

// startsPhrase reports whether a blocked phrase starts with the word whose
// skeleton is skel and goes on in the words after end. Any separators may
// sit between the words, as in "telegram.me" or "Telegram Me".
func (f Filter) startsPhrase(s string, end int, skel []byte) bool {
	if len(skel) == 0 {
		return false
	}
	for _, phrase := range f.phrases {
		if phrase[0][0] == skel[0] && coversRuns(skel, phrase[0]) && wordsFollow(s, end, phrase[1:]) {
			return true
		}
	}
	return false
}

// wordsFollow reports whether the words after i match want, in order.
func wordsFollow(s string, i int, want [][]byte) bool {
	var skelBuf [128]byte
	for _, w := range want {
		start, end := nextWord(s, i)
		if start == end || !coversRuns(text.AppendSkeleton(skelBuf[:0], s[start:end]), w) {
			return false
		}
		i = end
	}
	return true
}

// A word spelt out letter by letter ("n i g g e r", "s-c-a-m") is joined
// back up for Block rules only: masking or swapping letters spread over a
// line would mangle it more than it helps.
const (
	maxSpelled = 16
	// maxLetterGap is the most separator bytes between two spelt-out
	// letters, as in "s - c - a - m".
	maxLetterGap = 3
)

// startsSpelledBlock reports whether the one-letter word with skeleton
// first, ending at end, starts a blocked word spelt out letter by letter.
// Most words are longer than one letter, so this returns at once.
func (f Filter) startsSpelledBlock(s string, end int, first []byte) bool {
	if utf8.RuneCount(first) != 1 {
		return false
	}
	var joinedBuf [maxSpelled * utf8.UTFMax]byte
	joined := append(joinedBuf[:0], first...)
	for range maxSpelled - 1 {
		start, stop := nextWord(s, end)
		if start == stop || start-end > maxLetterGap || stop-start > 4*utf8.UTFMax {
			return false
		}
		var letterBuf [8 * utf8.UTFMax]byte
		letter := text.AppendSkeleton(letterBuf[:0], s[start:stop])
		if utf8.RuneCount(letter) != 1 {
			return false
		}
		joined = append(joined, letter...)
		if action, ok := f.ruleFor(joined); ok && action == Block {
			return true
		}
		end = stop
	}
	return false
}

// grow makes the output buffer on first use.
func grow(b []byte, size int) []byte {
	if b == nil {
		return make([]byte, 0, size+16)
	}
	return b
}

// notWord splits words. Combining marks belong to the word: Hindi vowel
// signs (matras) are marks, and splitting on them would break every word.
// Invisible format characters (zero-width spaces, joiners) belong to it
// too, so hiding one inside a word does not split it in two.
// ASCII, most of every message, is answered from a table instead of the
// Unicode range tables: a quarter of Apply's time on English text.
func notWord(r rune) bool {
	if r < utf8.RuneSelf {
		return !asciiWord[r]
	}
	return !unicode.IsLetter(r) && !unicode.IsMark(r) && !unicode.IsNumber(r) && !unicode.Is(unicode.Cf, r)
}

// asciiWord marks the ASCII letters and digits, the only ASCII runes that
// are letters, marks or numbers.
var asciiWord = func() (t [utf8.RuneSelf]bool) {
	for r := range rune(utf8.RuneSelf) {
		t[r] = unicode.IsLetter(r) || unicode.IsNumber(r)
	}
	return t
}()

// Live is the filter in force; Store swaps it for every later Load.
type Live struct {
	p atomic.Pointer[Filter]
}

func NewLive(f Filter) *Live {
	l := &Live{}
	l.Store(f)
	return l
}

func (l *Live) Load() Filter   { return *l.p.Load() }
func (l *Live) Store(f Filter) { l.p.Store(&f) }
