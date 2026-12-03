package filter

import (
	"strings"
)

// Links, phone numbers, UPI IDs and email addresses move people off Drift
// or take their money; they were the spam bot's way past the app-name
// filter (cmd/spambot). Links are refused outright, everywhere. The rest
// are hidden like app names, until two people choose to get closer.

// linkTLDs are endings that make "word.ending" a web address. Endings that
// are also short English words ("me", "in", "so", "to", "it", "is", "at",
// "be", "us", "co") are left out, so "ok.so" and "done.it" stay ordinary
// text; their real uses (t.me, wa.me) are in linkHosts.
var linkTLDs = map[string]bool{
	"com": true, "net": true, "org": true, "io": true, "ly": true, "gg": true,
	"xyz": true, "app": true, "dev": true, "link": true, "site": true,
	"online": true, "club": true, "live": true, "top": true, "info": true,
	"biz": true, "tv": true, "cc": true, "ws": true, "ru": true, "shop": true,
	"store": true, "vip": true, "fun": true, "pro": true, "icu": true,
	"tk": true, "ml": true, "ga": true, "cf": true, "onion": true, "page": true,
	"ee": true, "gl": true, "su": true, "cn": true, "uk": true, "de": true,
	"fr": true, "pk": true, "bd": true, "ph": true, "id": true, "lk": true,
	"np": true, "ae": true, "sg": true, "website": true,
	"space": true, "today": true, "chat": true, "games": true, "cam": true,
	"sex": true, "porn": true, "xxx": true, "dating": true, "click": true,
}

// linkHosts are hosts whose ending is a common word, so linkTLDs leaves
// them out: link shorteners and chat invites.
var linkHosts = map[string]bool{
	"t.me": true, "wa.me": true, "telegram.me": true, "m.me": true,
	"youtu.be": true, "goo.gl": true, "is.gd": true, "v.gd": true,
	"bit.do": true, "lnkd.in": true, "db.tt": true, "qr.co": true,
	"t.co": true, "amzn.to": true, "linktr.ee": true,
}

// spelledTLDs are the endings people spell out to dodge a link filter:
// "hotpics dot com".
var spelledTLDs = map[string]bool{"com": true, "net": true, "org": true, "io": true, "in": true, "me": true, "co": true, "xyz": true, "ly": true}

// Every message passes HasLink and HidePersonal, so they read s in place,
// one pass each, and classify a byte with one table lookup (byteClass)
// rather than a chain of comparisons. A pattern library (regexp,
// Aho-Corasick) earns its keep with hundreds of patterns; these are a
// handful of shapes around words, so walking the words once is cheaper.

const (
	clsLetter   = 1 << iota // ASCII letter
	clsDigit                // ASCII digit
	clsHost                 // letter, digit or '-': part of a host name
	clsHandle               // host byte, '.' or '_': part of "name@host"
	clsPhoneGap             // what may sit between a phone number's digits
)

var byteClass = func() (t [256]uint8) {
	for b := 'a'; b <= 'z'; b++ {
		t[b] |= clsLetter | clsHost | clsHandle
		t[b-'a'+'A'] |= clsLetter | clsHost | clsHandle
	}
	for b := '0'; b <= '9'; b++ {
		t[b] |= clsDigit | clsHost | clsHandle
	}
	t['-'] |= clsHost | clsHandle | clsPhoneGap
	t['.'] |= clsHandle | clsPhoneGap
	t['_'] |= clsHandle
	for _, b := range []byte(" ()+/") {
		t[b] |= clsPhoneGap
	}
	return t
}()

func is(b byte, class uint8) bool { return byteClass[b]&class != 0 }

// word is the next run of ASCII letters and digits at or after i: s[start:end].
// end is len(s) when there is none.
func word(s string, i int) (start, end int) {
	for i < len(s) && !is(s[i], clsLetter|clsDigit) {
		i++
	}
	start = i
	for i < len(s) && is(s[i], clsLetter|clsDigit) {
		i++
	}
	return start, i
}

// HasLink reports whether s carries a web address: a scheme ("https://"),
// "www.", a host like "pics.com" or "t.me", or one spelled out as
// "pics dot com". Full-width and ideographic dots count as dots.
func HasLink(s string) bool {
	prevWord, afterDot := false, false // a word came before; the last word was "dot"
	for i := 0; i < len(s); {
		start, end := word(s, i)
		if start == end {
			return false
		}
		w := s[start:end]
		if afterDot && prevWord && isIn(spelledTLDs, w) {
			return true
		}
		if strings.HasPrefix(s[end:], "://") {
			return true
		}
		if dot := dotAt(s, end); dot > 0 {
			if strings.EqualFold(w, "www") || hostEndsAt(s, start, end+dot) {
				return true
			}
		}
		prevWord, afterDot = prevWord || !strings.EqualFold(w, "dot"), strings.EqualFold(w, "dot")
		i = end
	}
	return false
}

// hostEndsAt reports whether the letters at s[from:] end a host that
// starts at label: "pics.com", or a whole known host such as "t.me". The
// label may hold '-' ("my-pics.com").
func hostEndsAt(s string, label, from int) bool {
	for label > 0 && is(s[label-1], clsHost) {
		label--
	}
	end := from
	for end < len(s) && is(s[end], clsLetter) {
		end++
	}
	if end == from || end < len(s) && is(s[end], clsHost) {
		return false // no ending, or one that runs into more word ("3.5km")
	}
	return isIn(linkTLDs, s[from:end]) || s[from-1] == '.' && isIn(linkHosts, s[label:end])
}

// dotAt is the byte length of a dot at s[i] ('.', '．', '。' or '｡'), or 0.
func dotAt(s string, i int) int {
	if i >= len(s) {
		return 0
	}
	switch s[i] {
	case '.':
		return 1
	case 0xE3, 0xEF: // the first byte of every wide dot; most bytes stop here
	default:
		return 0
	}
	for _, d := range [...]string{"．", "。", "｡"} {
		if strings.HasPrefix(s[i:], d) {
			return len(d)
		}
	}
	return 0
}

// isIn reports whether the lower-case form of w is in set, without
// allocating: sets hold only short words, so w is lowered on the stack.
func isIn(set map[string]bool, w string) bool {
	var buf [24]byte
	if len(w) > len(buf) {
		return false
	}
	return set[string(appendLower(buf[:0], w))]
}

// appendLower appends s to dst with ASCII letters in lower case.
func appendLower(dst []byte, s string) []byte {
	for i := 0; i < len(s); i++ {
		b := s[i]
		if is(b, clsLetter) {
			b |= 0x20
		}
		dst = append(dst, b)
	}
	return dst
}

// HidePersonal replaces phone numbers, UPI IDs and email addresses in s
// with Hidden, and reports whether it hid any.
func HidePersonal(s string) (string, bool) {
	var handles, phones bool
	if strings.IndexByte(s, '@') >= 0 { // most lines have none; IndexByte is vectorised
		s, handles = hideHandles(s)
	}
	s, phones = hidePhones(s)
	return s, handles || phones
}

// hideHandles hides "name@host" (an email or a UPI ID such as
// "name@okaxis" or "98765@ybl"). A mention ("@asha") has nothing before
// the '@' and stays.
func hideHandles(s string) (string, bool) {
	var b strings.Builder
	prev, hid := 0, false
	for i := 1; i < len(s)-1; i++ {
		if s[i] != '@' || !is(s[i-1], clsHandle) || !is(s[i+1], clsHandle) {
			continue
		}
		start := i - 1
		for start > 0 && is(s[start-1], clsHandle) {
			start--
		}
		end := i + 1
		for end < len(s) && is(s[end], clsHandle) {
			end++
		}
		for end > i+1 && s[end-1] == '.' {
			end-- // a full stop ending the sentence
		}
		if start < prev || end-(i+1) < 2 {
			continue
		}
		b.WriteString(s[prev:start])
		b.WriteString(Hidden)
		prev, i, hid = end, end, true
	}
	if !hid {
		return s, false
	}
	b.WriteString(s[prev:])
	return b.String(), true
}

// minPhoneDigits is the fewest digits that make a phone number. Mobile
// numbers have 10 (11 or 12 with a country code); a date written as
// "12 03 1999" has 8, so 8 would hide birthdays.
const minPhoneDigits = 9

// maxPhoneGap is the most separator bytes between two parts of a number:
// "98765 - 43210".
const maxPhoneGap = 3

// numberWords are digits spelled out, as in "nine eight seven six".
var numberWords = map[string]bool{
	"zero": true, "one": true, "two": true, "three": true, "four": true,
	"five": true, "six": true, "seven": true, "eight": true, "nine": true,
}

// hidePhones hides runs of minPhoneDigits or more digits, written as
// numbers or words, split by spaces, dashes, dots, brackets or a '+':
// "9876543210", "+91 98765 43210", "98 76 54 32 10", "nine eight seven...".
// It walks the words once, keeping the current run's start, end and
// digit count.
func hidePhones(s string) (string, bool) {
	var b strings.Builder
	prev, hid := 0, false
	runStart, runEnd, digits := 0, 0, 0
	flush := func() {
		if digits >= minPhoneDigits {
			for runStart > prev && (s[runStart-1] == '+' || s[runStart-1] == '(') {
				runStart-- // "+91", "(987)"
			}
			b.WriteString(s[prev:runStart])
			b.WriteString(Hidden)
			prev, hid = runEnd, true
		}
		digits = 0
	}
	for i := 0; i < len(s); {
		start, end := word(s, i)
		if start == end {
			break
		}
		n := phoneDigits(s[start:end])
		if digits > 0 && (n == 0 || !isPhoneGap(s[runEnd:start])) {
			flush()
		}
		if n > 0 {
			if digits == 0 {
				runStart = start
			}
			digits += n
			runEnd = end
		}
		i = end
	}
	flush()
	if !hid {
		return s, false
	}
	b.WriteString(s[prev:])
	return b.String(), true
}

// phoneDigits is how many digits the word w adds to a phone number: its
// length if it is all digits, 1 for a number word, otherwise 0.
func phoneDigits(w string) int {
	if len(w) <= 5 && isIn(numberWords, w) {
		return 1
	}
	for i := 0; i < len(w); i++ {
		if !is(w[i], clsDigit) {
			return 0
		}
	}
	return len(w)
}

// isPhoneGap reports whether gap may sit inside a phone number.
func isPhoneGap(gap string) bool {
	if len(gap) > maxPhoneGap {
		return false
	}
	for i := 0; i < len(gap); i++ {
		if !is(gap[i], clsPhoneGap) {
			return false
		}
	}
	return true
}
