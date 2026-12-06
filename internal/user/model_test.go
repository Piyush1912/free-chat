package user

import (
	"strings"
	"testing"
)

func TestProfileInputParse(t *testing.T) {
	valid := ProfileInput{Name: "cool_guest1", Gender: "female", Age: 25, About: "hi", Location: "Mumbai"}
	with := func(edit func(*ProfileInput)) ProfileInput {
		in := valid
		edit(&in)
		return in
	}

	tests := []struct {
		name string
		in   ProfileInput
		ok   bool
	}{
		{"valid", valid, true},
		{"dots and dashes", with(func(in *ProfileInput) { in.Name = "ravi.k-99" }), true},
		{"hindi name", with(func(in *ProfileInput) { in.Name = "राहुल" }), false},
		{"tamil name", with(func(in *ProfileInput) { in.Name = "கார்த்திக்" }), false},
		{"inner space", with(func(in *ProfileInput) { in.Name = "Ravi K" }), false},
		{"spaces around are dropped", with(func(in *ProfileInput) { in.Name = "  ravi_k " }), true},
		{"no tags", with(func(in *ProfileInput) { in.Tags = nil }), true},
		{"free-form tags in any script", with(func(in *ProfileInput) { in.Tags = []string{"night owl", "K-pop", "क्रिकेट"} }), true},
		{"location with punctuation", with(func(in *ProfileInput) { in.Location = "St. John's, NL" }), true},
		{"empty location", with(func(in *ProfileInput) { in.Location = "" }), true},
		{"name too short", with(func(in *ProfileInput) { in.Name = "a" }), false},
		{"name too long", with(func(in *ProfileInput) { in.Name = strings.Repeat("a", 33) }), false},
		{"name symbols", with(func(in *ProfileInput) { in.Name = "bad<name>" }), false},
		{"reserved name", with(func(in *ProfileInput) { in.Name = "Real_Admin" }), false},
		{"reserved with Cyrillic a", with(func(in *ProfileInput) { in.Name = "\u0430dmin" }), false},
		{"reserved full-width", with(func(in *ProfileInput) { in.Name = "\uff41dmin" }), false},
		{"reserved with accent", with(func(in *ProfileInput) { in.Name = "adm\u0301in" }), false},
		{"reserved with digit", with(func(in *ProfileInput) { in.Name = "adm1n" }), false},
		{"stacked marks", with(func(in *ProfileInput) { in.Name = "a\u0301\u0302\u0303\u0304b" }), false},
		{"name of only marks", with(func(in *ProfileInput) { in.Name = "a" + strings.Repeat("\u0301", 30) }), false},
		{"Vietnamese marks", with(func(in *ProfileInput) { in.Name = "Nguye\u0302\u0303n" }), false},
		{"Russian name", with(func(in *ProfileInput) { in.Name = "\u0410\u043d\u043d\u0430" }), false},
		{"other signs", with(func(in *ProfileInput) { in.Name = "ravi@home" }), false},
		{"under 18", with(func(in *ProfileInput) { in.Age = 17 }), false},
		{"over 99", with(func(in *ProfileInput) { in.Age = 120 }), false},
		{"unknown gender", with(func(in *ProfileInput) { in.Gender = "robot" }), false},
		{"four tags", with(func(in *ProfileInput) { in.Tags = []string{"a", "b", "c", "d"} }), false},
		{"tag too long", with(func(in *ProfileInput) { in.Tags = []string{strings.Repeat("a", 21)} }), false},
		{"tag markup", with(func(in *ProfileInput) { in.Tags = []string{"<b>hi</b>"} }), false},
		{"about too long", with(func(in *ProfileInput) { in.About = strings.Repeat("é", 141) }), false},
		{"location too long", with(func(in *ProfileInput) { in.Location = strings.Repeat("a", 41) }), false},
		{"location markup", with(func(in *ProfileInput) { in.Location = "<script>" }), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := tt.in.Parse()
			if (err == nil) != tt.ok {
				t.Fatalf("ok = %v, err = %v", tt.ok, err)
			}
			if tt.ok && p.Tags == nil {
				t.Fatal("tags must never be nil, so they encode as []")
			}
		})
	}
}

func TestParseAboutDropsControls(t *testing.T) {
	got, err := ParseAbout("hi \u202etxt.exe\x00 \U0001F468\u200d\U0001F469")
	if want := "hi txt.exe \U0001F468\u200d\U0001F469"; err != nil || got != want {
		t.Fatalf("ParseAbout = %q, %v; want %q", got, err, want)
	}
}

func TestNameKey(t *testing.T) {
	same := [][2]string{{"sec2oju86", "s\u00e9c2oju86"}, {"Rene", "ren\u00e9"}, {"ravi", "RAVI"}}
	for _, p := range same {
		if NameKey(p[0]) != NameKey(p[1]) {
			t.Errorf("%q and %q must be one name", p[0], p[1])
		}
	}
	different := [][2]string{{"ravi", "ravi1"}, {"asha", "\u0430sha"}, {"rene", "renee"}}
	for _, p := range different {
		if NameKey(p[0]) == NameKey(p[1]) {
			t.Errorf("%q and %q must be different names", p[0], p[1])
		}
	}
}

func TestScreened(t *testing.T) {
	screen := func(s string) (string, bool, bool) {
		switch {
		case strings.Contains(s, "scam"):
			return s, false, true
		case strings.Contains(s, "darn"):
			return strings.ReplaceAll(s, "darn", "d***"), true, false
		}
		return s, false, false
	}
	p := Profile{Name: "ravi", About: "darn good", Location: "Pune"}

	got, err := p.Screened(screen)
	if err != nil || got.About != "d*** good" {
		t.Fatalf("masked about: %+v, %v", got, err)
	}
	if _, err := (Profile{Name: "darnit"}).Screened(screen); err == nil {
		t.Fatal("a name that trips the filter must be rejected, not masked")
	}
	if _, err := (Profile{Name: "ok", Location: "scam city"}).Screened(screen); err == nil {
		t.Fatal("a blocked word in location must be rejected")
	}
}

func TestRoleLadder(t *testing.T) {
	if !RoleAdmin.Outranks(RoleModerator) || RoleModerator.Outranks(RoleModerator) || RoleUser.Outranks(RoleUser) {
		t.Fatal("outrank must be strict")
	}
	if !RoleModerator.AtLeast(RoleModerator) || RoleUser.AtLeast(RoleModerator) {
		t.Fatal("AtLeast is inclusive")
	}
}

func TestParseTags(t *testing.T) {
	got, err := ParseTags([]string{"  night   owl ", "Night Owl", "", "music"})
	if err != nil || strings.Join(got, "|") != "night owl|music" {
		t.Fatalf("got %q, %v; want spaces collapsed, blanks and case-duplicates dropped", got, err)
	}
	// Duplicates do not count towards the limit.
	if _, err := ParseTags([]string{"a", "A", "b", "c"}); err != nil {
		t.Fatalf("three distinct tags must pass: %v", err)
	}
}
