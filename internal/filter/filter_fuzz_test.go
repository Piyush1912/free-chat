package filter

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// fuzzMaxLen is small so the fuzzer reaches the truncation path often.
const fuzzMaxLen = 64

// maxGrowth bounds how much longer filtering can make a line: the worst
// swap is a two-letter app name ("fb") becoming "[hidden]", four times
// longer.
const maxGrowth = 4

// FuzzApply runs every message, card and letter's filter on arbitrary
// text. It must not panic, must keep the line bounded and valid, and a
// line it refuses must stay refused however much text surrounds it, or a
// slur could be smuggled out by padding.
func FuzzApply(f *testing.F) {
	for _, seed := range []string{
		"hello there", "add me on snapchat", "s n a p", "sn@p", "1nsta", "what's app", "fb fb fb fb",
		"you bitch", "BITCH", "nigger", "niggers!", "this is a scam", "darn it", "telegram.me",
		"ni\u200bgger", "\uff4e\uff49\uff47\uff47\uff45\uff52", "\u0455nap", "\u202ehello", "a\x00b", "\xff\xfe",
		"\u0928\u092e\u0938\u094d\u0924\u0947", strings.Repeat("\U0001F600", 100), strings.Repeat("fb ", 40),
	} {
		f.Add(seed, "and more")
	}
	rules := []Rule{{Word: "darn", Action: Mask}, {Word: "scam", Action: Block}, {Word: "telegram me", Action: Block}}
	flt := New(fuzzMaxLen, rules)
	f.Fuzz(func(t *testing.T, s, pad string) {
		open, closeRes := flt.Apply(s), flt.ApplyClose(s)
		if open.Blocked != closeRes.Blocked {
			t.Fatalf("Apply and ApplyClose disagree on blocking %q", s)
		}
		for _, r := range []Result{open, closeRes} {
			if n := utf8.RuneCountInString(r.Content); n > fuzzMaxLen*maxGrowth {
				t.Fatalf("%q grew to %d runes", s, n)
			}
			if utf8.ValidString(s) && !utf8.ValidString(r.Content) {
				t.Fatalf("valid %q became invalid UTF-8 %q", s, r.Content)
			}
			if r.Blocked && !r.Filtered {
				t.Fatalf("%q blocked but not marked filtered", s)
			}
		}
		if !open.Blocked || utf8.RuneCountInString(s)+utf8.RuneCountInString(pad)+1 > fuzzMaxLen {
			return
		}
		for _, padded := range []string{pad + " " + s, s + " " + pad} {
			if !flt.Apply(padded).Blocked {
				t.Fatalf("%q is refused alone but passes as %q", s, padded)
			}
		}
	})
}

// FuzzNormalize checks the canonical form rules and repeat-spam use: it
// must be stable, so a stored rule matches the text it was made from.
func FuzzNormalize(f *testing.F) {
	for _, seed := range []string{"Telegram.me", "  BUY now!! ", "\u0130stanbul", "\u1e9e", "a\u0301", "\xff"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, s string) {
		n := Normalize(s)
		if again := Normalize(n); again != n {
			t.Fatalf("Normalize(%q) = %q, but Normalize of that is %q", s, n, again)
		}
		if strings.HasPrefix(n, " ") || strings.HasSuffix(n, " ") || strings.Contains(n, "  ") {
			t.Fatalf("Normalize(%q) = %q has stray spaces", s, n)
		}
	})
}
