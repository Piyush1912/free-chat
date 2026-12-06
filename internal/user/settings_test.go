package user

import (
	"testing"
	"time"
)

func TestKnockPolicyAdmits(t *testing.T) {
	guest := User{Kind: KindGuest, Profile: Profile{Gender: GenderMale}}
	member := User{Kind: KindMember, Profile: Profile{Gender: GenderFemale}}
	for _, tc := range []struct {
		policy KnockPolicy
		sender User
		want   bool
	}{
		{KnocksAnyone, guest, true},
		{KnocksMembers, guest, false},
		{KnocksMembers, member, true},
		{KnocksNobody, member, false},
		{KnocksWomen, member, true},
		{KnocksWomen, guest, false},
		{KnocksMen, guest, true},
		{KnocksMen, member, false},
	} {
		if got := tc.policy.Admits(tc.sender); got != tc.want {
			t.Errorf("%s admits %s %s = %v, want %v", tc.policy, tc.sender.Kind, tc.sender.Profile.Gender, got, tc.want)
		}
	}
}

// Only women and only men mean exactly that stored gender: everyone else
// is refused under both, and hiding the gender changes nothing.
func TestGenderPoliciesUseTheStoredGender(t *testing.T) {
	for _, g := range []Gender{GenderNonBinary, GenderFemboy, GenderOther, GenderCouple} {
		u := User{Kind: KindMember, Profile: Profile{Gender: g}}
		if KnocksWomen.Admits(u) || KnocksMen.Admits(u) {
			t.Errorf("%s was admitted by a gender-only policy", g)
		}
	}
	hidden := User{Profile: Profile{Gender: GenderMale}, Settings: Settings{HideGender: true}}
	if KnocksWomen.Admits(hidden) || !KnocksMen.Admits(hidden) {
		t.Error("a hidden gender must still be the one checked")
	}
}

func TestSettingsParsers(t *testing.T) {
	if p, err := ParseKnockPolicy("members"); err != nil || p != KnocksMembers {
		t.Errorf("members: %q %v", p, err)
	}
	for _, raw := range []string{"women", "men"} {
		if p, err := ParseKnockPolicy(raw); err != nil || string(p) != raw {
			t.Errorf("%s: %q %v", raw, p, err)
		}
	}
	if _, err := ParseKnockPolicy("friends"); err == nil {
		t.Error("an unknown knock policy must be refused")
	}
}

func TestHiddenGenderShowsOnlyOnceKnown(t *testing.T) {
	u := User{ID: 1, Profile: Profile{Name: "asha", Gender: GenderFemale, Age: 25},
		Settings: Settings{HideGender: true}}

	card := ToCard(u, time.Time{})
	if card.Gender != "" {
		t.Fatalf("stranger sees gender %q", card.Gender)
	}
	// The browser colours the face from the card's gender, so an empty one
	// is all a stranger gets: no face address in the card can leak it.
	if known := ToKnown(u, time.Time{}); known.Gender != GenderFemale {
		t.Fatalf("an open chat sees gender, got %q", known.Gender)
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
