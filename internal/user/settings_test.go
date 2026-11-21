package user

import (
	"strings"
	"testing"
	"time"
)

func TestKnockPolicyAdmits(t *testing.T) {
	for _, tc := range []struct {
		policy KnockPolicy
		sender Kind
		want   bool
	}{
		{KnocksAnyone, KindGuest, true},
		{KnocksMembers, KindGuest, false},
		{KnocksMembers, KindMember, true},
		{KnocksNobody, KindMember, false},
	} {
		if got := tc.policy.Admits(tc.sender); got != tc.want {
			t.Errorf("%s admits %s = %v, want %v", tc.policy, tc.sender, got, tc.want)
		}
	}
}

func TestSettingsParsers(t *testing.T) {
	if _, err := ParseAura("ember"); err != nil {
		t.Error(err)
	}
	if a, err := ParseAura(""); err != nil || a != "" {
		t.Errorf("empty clears the aura: %q %v", a, err)
	}
	if _, err := ParseAura("neon"); err == nil {
		t.Error("an aura outside the set must be refused")
	}
	if _, err := ParseKnockPolicy("friends"); err == nil {
		t.Error("an unknown knock policy must be refused")
	}
}

func TestHiddenGenderShowsOnlyOnceKnown(t *testing.T) {
	u := User{ID: 1, Profile: Profile{Name: "asha", Gender: GenderFemale, Age: 25},
		Settings: Settings{HideGender: true, Aura: "rose"}}

	card := ToCard(u, time.Time{})
	if card.Gender != "" {
		t.Fatalf("stranger sees gender %q", card.Gender)
	}
	// The face is coloured by gender, so a hidden gender must not leak
	// through the face's URL either.
	if card.Aura != "rose" || !strings.HasPrefix(card.Avatar, "/avatar/v3/unset/") {
		t.Fatalf("card = %+v", card)
	}
	if known := ToKnown(u, time.Time{}); known.Gender != GenderFemale || !strings.HasPrefix(known.Avatar, "/avatar/v3/female/") {
		t.Fatalf("an open chat sees gender, got %q %q", known.Gender, known.Avatar)
	}
	u.Settings.HideGender = false
	if ToCard(u, time.Time{}).Gender != GenderFemale {
		t.Fatal("gender shows by default")
	}
}

func TestCardShowsKnockPolicyOnlyWhenLimited(t *testing.T) {
	u := User{ID: 1, Profile: Profile{Name: "asha", Age: 25}, Settings: Settings{KnocksFrom: KnocksAnyone}}
	if got := ToCard(u, time.Time{}).KnocksFrom; got != "" {
		t.Errorf("anyone is left off the card, got %q", got)
	}
	for _, p := range []KnockPolicy{KnocksMembers, KnocksNobody} {
		u.Settings.KnocksFrom = p
		if got := ToCard(u, time.Time{}).KnocksFrom; got != p {
			t.Errorf("card knocks_from = %q, want %q", got, p)
		}
	}
}

func TestRevealedNamesThePhoto(t *testing.T) {
	photo, key := uint64(42), "abc.jpg"
	u := User{ID: 1, Profile: Profile{Name: "asha", Age: 25}, PhotoID: &photo, PhotoKey: &key}
	if r := ToRevealed(u, time.Time{}, "/media/t/x/full"); r.PhotoID != photo || r.Photo == "" {
		t.Fatalf("revealed = %+v", r)
	}
	u.PhotoKey = nil // a moderator removed it
	if r := ToRevealed(u, time.Time{}, "/media/t/x/full"); r.PhotoID != 0 || r.Photo != "" {
		t.Fatalf("a removed photo must not be named: %+v", r)
	}
}
