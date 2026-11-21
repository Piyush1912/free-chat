package text

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

// Fold is the form in which two names count as the same name. The users
// table compares names with utf8mb4_0900_ai_ci, which ignores case and
// accents, so "René" and "rene" are one name there. Anything that decides
// whether a name is free must fold the same way, or a look-alike name
// could slip past one check and take over the other.
//
// Fold may treat a few more names as equal than MySQL does (it drops every
// non-spacing mark), which only ever refuses a name, never lets one through.
func Fold(s string) string {
	if isASCII(s) {
		return strings.ToLower(s) // returns s itself when already lower case
	}
	decomposed := norm.NFKD.String(s)
	bare := strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return r
	}, decomposed)
	return cases.Fold().String(bare)
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// AppendSkeleton appends the matching form of s to dst. Word filters and
// the reserved-name check compare skeletons, so a word written to look
// right while being spelt differently still matches: "ni\u200bgger" (a
// hidden space), "ｓｎａｐ" (full-width), "snap" with Cyrillic letters, and
// "n1gger" all reduce to plain lower-case Latin letters. Only matching
// uses it; shown text keeps its own letters.
//
// It drops invisible format characters, applies compatibility
// decomposition, drops accents on Latin letters, maps Cyrillic and Greek
// look-alikes to Latin, lower-cases, and turns look-alike digits and
// symbols into letters. Marks on other scripts stay: Hindi vowel signs are
// marks, and dropping them would make different words match.
//
// It runs on every word of every message, so it allocates nothing when
// dst has room, and ASCII takes a table lookup per byte.
func AppendSkeleton(dst []byte, s string) []byte {
	for i := 0; i < len(s); {
		if c := s[i]; c < utf8.RuneSelf {
			dst = append(dst, asciiSkeleton[c])
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if d := norm.NFKD.PropertiesString(s[i:]).Decomposition(); d != nil {
			for _, dr := range string(d) { // no copy: ranging over a conversion
				dst = appendSkeletonRune(dst, dr)
			}
		} else {
			dst = appendSkeletonRune(dst, r)
		}
		i += size
	}
	return dst
}

// asciiSkeleton is appendSkeletonRune for every ASCII byte.
var asciiSkeleton = func() (t [utf8.RuneSelf]byte) {
	for c := range byte(utf8.RuneSelf) {
		t[c] = c
		if l, ok := LookalikeLetter(rune(c)); ok {
			t[c] = l
		}
	}
	return t
}()

// appendSkeletonRune appends one already-decomposed rune's matching form.
func appendSkeletonRune(dst []byte, r rune) []byte {
	if r < utf8.RuneSelf {
		if l, ok := LookalikeLetter(r); ok {
			return append(dst, l)
		}
		return append(dst, byte(r))
	}
	switch {
	case mayBeFormat(r) && unicode.Is(unicode.Cf, r):
		return dst
	case endsInLatinLetter(dst) && unicode.Is(unicode.Mn, r):
		return dst
	}
	r = unicode.ToLower(r)
	if l, ok := latinLookalike(r); ok {
		return append(dst, l)
	}
	return utf8.AppendRune(dst, r)
}

// mayBeFormat is false for runes that cannot be format characters. No
// format character sits between U+0900 and U+180D, where Indic, Thai and
// other scripts live, so their text skips the slower table lookup.
func mayBeFormat(r rune) bool { return r < 0x900 || r >= 0x180e }

func endsInLatinLetter(b []byte) bool {
	return len(b) > 0 && 'a' <= b[len(b)-1] && b[len(b)-1] <= 'z'
}

// LookalikeLetter lower-cases an ASCII letter and undoes the usual swaps
// of digits and symbols for letters ("sn@p", "1nsta", "n1gger"). ok is
// false for any other rune.
func LookalikeLetter(r rune) (letter byte, ok bool) {
	switch {
	case 'a' <= r && r <= 'z':
		return byte(r), true
	case 'A' <= r && r <= 'Z':
		return byte(r) + 'a' - 'A', true
	}
	switch r {
	case '0':
		return 'o', true
	case '1':
		return 'i', true
	case '3':
		return 'e', true
	case '4', '@':
		return 'a', true
	case '5', '$':
		return 's', true
	case '7':
		return 't', true
	}
	return 0, false
}

// latinLookalike maps a lower-case Cyrillic or Greek letter that looks
// like a Latin one to that Latin letter. The table is small on purpose:
// only shapes people actually swap in to dodge a filter.
func latinLookalike(r rune) (byte, bool) {
	if r < 0x3b1 || r > 0x51d {
		return 0, false // outside Greek and Cyrillic: most text stops here
	}
	l, ok := lookalikes[r]
	return l, ok
}

var lookalikes = map[rune]byte{
	// Cyrillic
	'а': 'a', 'в': 'b', 'е': 'e', 'к': 'k', 'м': 'm', 'н': 'h', 'о': 'o',
	'р': 'p', 'с': 'c', 'т': 't', 'у': 'y', 'х': 'x', 'ѕ': 's', 'і': 'i',
	'ј': 'j', 'һ': 'h', 'ԁ': 'd', 'ԛ': 'q', 'ԝ': 'w', 'ӏ': 'l', 'ү': 'y',
	// Greek
	'α': 'a', 'β': 'b', 'ε': 'e', 'ι': 'i', 'κ': 'k', 'ν': 'v', 'ο': 'o', 'ρ': 'p',
	'τ': 't', 'υ': 'u', 'χ': 'x', 'γ': 'y',
}

// AppendSqueezed appends skel with every run of one repeated rune cut to a
// single rune, so "niggerrr" and "snaaap" find their word.
func AppendSqueezed(dst, skel []byte) []byte {
	var prev rune = -1
	for i := 0; i < len(skel); {
		if c := skel[i]; c < utf8.RuneSelf {
			if rune(c) != prev {
				dst = append(dst, c)
				prev = rune(c)
			}
			i++
			continue
		}
		r, size := utf8.DecodeRune(skel[i:])
		if r != prev {
			dst = append(dst, skel[i:i+size]...)
			prev = r
		}
		i += size
	}
	return dst
}
