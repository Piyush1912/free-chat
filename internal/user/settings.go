package user

import (
	"github.com/v3danth/free-chat/internal/apperr"
)

// KnockPolicy is who may start a private chat with someone. Women on
// stranger-chat apps leave when they cannot control who reaches them, so
// the choice is theirs, not the app's.
type KnockPolicy string

const (
	KnocksAnyone  KnockPolicy = "anyone"
	KnocksMembers KnockPolicy = "members"
	KnocksNobody  KnockPolicy = "nobody"
	// KnocksWomen and KnocksMen admit only that stored gender. The stored
	// one, not the card's: a man who hides his gender must not slip past
	// a "women only" door.
	KnocksWomen KnockPolicy = "women"
	KnocksMen   KnockPolicy = "men"
)

// Admits reports whether sender may knock under p. It reads the sender's
// real kind and gender, never what their card shows.
func (p KnockPolicy) Admits(sender User) bool {
	switch p {
	case KnocksNobody:
		return false
	case KnocksMembers:
		return sender.Kind == KindMember
	case KnocksWomen:
		return sender.Profile.Gender == GenderFemale
	case KnocksMen:
		return sender.Profile.Gender == GenderMale
	}
	return true
}

// Settings are the choices a person makes about how they are seen and
// reached. They are separate from Profile because they are not text others
// read, so the word filter never needs to see them.
type Settings struct {
	KnocksFrom KnockPolicy
	// HideGender keeps gender off the card for anyone without an open chat.
	HideGender bool
	// HideCity keeps the city off the card and out of the city room, so
	// someone in a small town is placed by country only.
	HideCity bool
}

var errKnockFrom = apperr.New(apperr.Invalid, "knocks_from must be anyone, members, women, men or nobody")

func ParseKnockPolicy(s string) (KnockPolicy, error) {
	switch p := KnockPolicy(s); p {
	case KnocksAnyone, KnocksMembers, KnocksNobody, KnocksWomen, KnocksMen:
		return p, nil
	}
	return "", errKnockFrom
}
