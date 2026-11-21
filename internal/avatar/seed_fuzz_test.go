package avatar

import (
	"bytes"
	"net/url"
	"strings"
	"testing"
	"unicode/utf8"
)

// FuzzNormalize checks the name folding every face is seeded from. Cards
// link to the face by the normalized name, and the server normalizes the
// path again before drawing, so normalizing must be stable or a card would
// show someone else's face.
func FuzzNormalize(f *testing.F) {
	for _, seed := range []string{
		"Night_Owl ", "night owl", "\uff52\uff41\uff48\uff55\uff4c", "\u0130stanbul", "\u1e9e", "a\u0301", "\u2126",
		"\u0928\u092e\u0938\u094d\u0924\u0947", "\U0001F600", "\xff\xfe", "", "   ", "a\u200bb", "\ufb01ve",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, name string) {
		if !utf8.ValidString(name) {
			return // names are decoded from JSON and checked, so always valid
		}
		n := Normalize(name)
		if again := Normalize(n); again != n {
			t.Fatalf("Normalize(%q) = %q, but Normalize of that is %q", name, n, again)
		}
		if strings.HasPrefix(n, " ") || strings.HasSuffix(n, " ") || strings.Contains(n, "  ") {
			t.Fatalf("Normalize(%q) = %q has stray spaces", name, n)
		}
		if !utf8.ValidString(n) {
			t.Fatalf("valid %q became invalid %q", name, n)
		}
	})
}

// FuzzFaceURL follows a card's face link the way the server does: the
// path segment is unescaped and drawn. The face must be the one the card
// meant.
func FuzzFaceURL(f *testing.F) {
	for _, seed := range []string{"rahul", "Rahul ", "<script>", "a/b", "%2e%2e", "\u202egnp", "x\x00y"} {
		f.Add(seed, "female")
	}
	f.Fuzz(func(t *testing.T, name, gender string) {
		if len(name) > 128 || !utf8.ValidString(name) {
			return // the route refuses longer names; card names are valid UTF-8
		}
		link := URLV3(name, gender)
		segments := strings.Split(link, "/")
		if len(segments) != 5 {
			t.Fatalf("URLV3(%q) = %q is not /avatar/v3/{gender}/{name}", name, link)
		}
		served, err := url.PathUnescape(segments[4])
		if err != nil {
			t.Fatalf("URLV3(%q) = %q does not unescape: %v", name, link, err)
		}
		want, got := For3(name, gender), For3(served, segments[3])
		if want.Name != got.Name || want.Animal.Key != got.Animal.Key || want.Gender != got.Gender || want.draws != got.draws {
			t.Fatalf("card for %q links to the face of %q", name, served)
		}
		// The SVG is drawn from the seed alone, never from the name's text,
		// which is untrusted.
		if !bytes.Equal(FaceSVG(want), FaceSVG(got)) {
			t.Fatalf("the face for %q draws differently from its link", name)
		}
	})
}
