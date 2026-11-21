package user

import (
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// FuzzParseProfile runs the sign-up form's text through the parsers every
// card passes. Whatever is typed, an accepted card must keep to the
// column sizes and character rules other people's screens rely on.
func FuzzParseProfile(f *testing.F) {
	for _, seed := range [][4]string{
		{"rahul", "night owl", "cannot sleep", "Delhi"},
		{"Night  Owl ", " a ,  b ", "", "St. John's, NL"},
		{"\u0430dmin", "", "", ""}, {"adm\u0301in", "", "", ""}, {"ab\u200bcd", "", "", ""},
		{"abc\u202egnp", "", "hi \u202etxt.exe", "Delhi\u2067"}, {"a\x00b", "<b>x</b>", "a\x00b", "<"},
		{strings.Repeat("a", 33), strings.Repeat("t", 21), strings.Repeat("\U0001F600", 141), strings.Repeat("x", 41)},
		{"\u0928\u092e\u0938\u094d\u0924\u0947", "\u0939\u093f\u0902\u0926\u0940", "", ""},
	} {
		f.Add(seed[0], seed[1], seed[2], seed[3])
	}
	f.Fuzz(func(t *testing.T, name, tags, about, location string) {
		p, err := ProfileInput{Name: name, Gender: "other", Age: 30, Tags: strings.Split(tags, ","), About: about, Location: location}.Parse()
		if err != nil {
			return
		}
		if n := utf8.RuneCountInString(p.Name); n < 2 || n > maxName || hasInvisible(p.Name) {
			t.Fatalf("accepted name %q", p.Name)
		}
		if strings.Contains(strings.ToLower(p.Name), "admin") {
			t.Fatalf("accepted reserved name %q", p.Name)
		}
		if len(p.Tags) > maxTags {
			t.Fatalf("accepted %d tags", len(p.Tags))
		}
		for _, tag := range p.Tags {
			if n := utf8.RuneCountInString(tag); n < 1 || n > maxTag || hasInvisible(tag) {
				t.Fatalf("accepted tag %q", tag)
			}
		}
		if utf8.RuneCountInString(p.About) > maxAbout || utf8.RuneCountInString(p.Location) > maxLocation {
			t.Fatalf("accepted about %q or location %q over the limit", p.About, p.Location)
		}
		if hasInvisible(p.Location) {
			t.Fatalf("accepted location %q", p.Location)
		}
	})
}

// hasInvisible reports control and format characters (NUL, zero-width
// spaces, bidi overrides), which let one name pass for another on screen.
func hasInvisible(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return unicode.Is(unicode.Cc, r) || unicode.Is(unicode.Cf, r) })
}
