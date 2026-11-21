package text

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Clean removes control and invisible format characters from text other
// people will read. A right-to-left override can make "hi \u202etxt.exe" show
// as "hi exe.txt", and NUL or other control bytes can break what shows the
// text. Newlines stay.
//
// Two format characters are part of normal writing and stay where they do
// that job: a zero-width joiner or non-joiner between two visible
// characters (emoji such as a family or a flag with a rainbow, and Hindi
// or Persian spelling), and the tag characters after a black flag that
// spell a regional flag such as England's.
//
// Text with nothing to remove is returned as is, without allocating.
func Clean(s string) string {
	first := firstUnclean(s)
	if first < 0 {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	b.WriteString(s[:first])
	prev, _ := utf8.DecodeLastRuneInString(s[:first])
	for i := first; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		if keepsRune(prev, r, s[i:]) {
			b.WriteRune(r)
			prev = r
		}
	}
	return b.String()
}

// firstUnclean is the index of the first rune Clean would drop, or -1.
func firstUnclean(s string) int {
	prev := utf8.RuneError
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if (r >= utf8.RuneSelf || r < ' ' || r == 0x7f) && !keepsRune(prev, r, s[i+size:]) {
			return i
		}
		prev = r
		i += size
	}
	return -1
}

const (
	zeroWidthNonJoiner = '\u200c'
	zeroWidthJoiner    = '\u200d'
	blackFlag          = '\U0001F3F4'
)

// keepsRune reports whether r stays, given the rune kept before it and the
// text after it.
func keepsRune(prev, r rune, rest string) bool {
	switch {
	case r == '\n':
		return true
	case unicode.Is(unicode.Cc, r):
		return false
	case !unicode.Is(unicode.Cf, r):
		return true
	case r == zeroWidthJoiner || r == zeroWidthNonJoiner:
		next, _ := utf8.DecodeRuneInString(rest)
		return isVisible(prev) && rest != "" && isVisible(next)
	case isFlagTag(r):
		return prev == blackFlag || isFlagTag(prev)
	}
	return false
}

// isFlagTag reports whether r is a tag character (U+E0020 to U+E007F).
func isFlagTag(r rune) bool { return 0xe0020 <= r && r <= 0xe007f }

func isVisible(r rune) bool {
	return r != utf8.RuneError && !unicode.IsSpace(r) && !unicode.Is(unicode.Cc, r) && !unicode.Is(unicode.Cf, r)
}
