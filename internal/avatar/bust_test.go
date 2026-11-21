package avatar

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
)

// testdata/golden_v3.json was produced by the Faces v3 design canvas. A
// match means the same name and gender draw the same face in Go and in
// the prototype; a mismatch after a change means existing faces would be
// redrawn.
func TestFacesMatchPrototype(t *testing.T) {
	raw, err := os.ReadFile("testdata/golden_v3.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden []struct{ Name, Gender, Animal, Body, Layers string }
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	for _, want := range golden {
		f := For3(want.Name, want.Gender)
		l := f.layers()
		parts := []string{l.hairBack, l.shoulders, l.neck, l.ears, l.head, l.hairFront, l.drop}
		parts = append(parts, l.tones[:]...)
		parts = append(parts, l.inlay, l.dark, l.trim)
		parts = append(parts, l.ramp[:]...)
		parts = append(parts, l.inlayColour, l.darkColour, l.accent)
		for i, p := range parts {
			parts[i] = strings.Join(strings.Fields(p), " ")
		}
		sum := sha256.Sum256([]byte(strings.Join(parts, "|")))
		got := []string{f.Animal.Key, f.Body.Key, hex.EncodeToString(sum[:])[:16]}
		exp := []string{want.Animal, want.Body, want.Layers}
		if strings.Join(got, "|") != strings.Join(exp, "|") {
			t.Errorf("%q %s:\n got %v\nwant %v", want.Name, want.Gender, got, exp)
		}
	}
}

func TestGenderKey(t *testing.T) {
	for _, g := range []string{"female", "male", "non-binary", "femboy", "couple", "other"} {
		if GenderKey(g) != g {
			t.Errorf("GenderKey(%q) = %q", g, GenderKey(g))
		}
	}
	for _, g := range []string{"", "unset", "robot"} {
		if GenderKey(g) != GenderUnset {
			t.Errorf("GenderKey(%q) = %q, want unset", g, GenderKey(g))
		}
	}
}

// The accent must never be close to the gender colour, or it would read
// as part of the mask's body rather than a mark of the person.
func TestAccentStaysAwayFromGender(t *testing.T) {
	for g, base := range genderColours {
		for i := range 100 {
			a := accentFor(base, float64(i)/100)
			bh, ah := hue(base), hue(a)
			gap := min(abs(ah-bh), 360-abs(ah-bh))
			if bh >= 0 && ah >= 0 && gap < 50 {
				t.Errorf("%s: accent %s only %.0f degrees from %s", g, a, gap, base)
			}
		}
	}
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}

func TestFaceEndpoint(t *testing.T) {
	mux := http.NewServeMux()
	Routes(mux, StylePoly)
	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		return rec
	}
	rec := get(URLV3("Night Owl", "female"))
	body := rec.Body.String()
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/svg+xml" || !strings.HasPrefix(body, "<svg") {
		t.Fatalf("face: %d %s %.80s", rec.Code, rec.Header().Get("Content-Type"), body)
	}
	if !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Errorf("cache: %s", rec.Header().Get("Cache-Control"))
	}
	if strings.Contains(body, "night owl") {
		t.Error("the name must not appear in the image")
	}
	if get(URLV3("Night Owl", "male")).Body.String() == body {
		t.Error("gender must change the face")
	}
	if rec := get("/avatar/v3/robot/night%20owl"); rec.Code != http.StatusBadRequest {
		t.Errorf("unknown gender: %d", rec.Code)
	}
	if got, want := URLV3("  Night  Owl ", ""), "/avatar/v3/unset/night%20owl"; got != want {
		t.Errorf("URLV3 = %q, want %q", got, want)
	}
}

// A miss in the render cache draws the face; a room of new people means a
// burst of misses.
func BenchmarkFaceSVG(b *testing.B) {
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		FaceSVG(For3("bench "+strconv.Itoa(i%500), "female"))
		i++
	}
}
