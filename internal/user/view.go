package user

import (
	"time"

	"github.com/v3danth/free-chat/internal/mediapath"
)

// Card is what everyone online sees: the pixel face, never the photo. A
// member's photo is only sent to people they have grown close to;
// HasPhoto lets the other side know there is one to look forward to.
type Card struct {
	ID   uint64 `json:"id"`
	Kind Kind   `json:"kind"`
	Role Role   `json:"role"`
	Name string `json:"name"`
	// Gender is empty when the person hides it from strangers.
	Gender      Gender   `json:"gender,omitempty"`
	Age         uint8    `json:"age"`
	Tags        []string `json:"tags"`
	About       string   `json:"about,omitempty"`
	Location    string   `json:"location,omitempty"`
	Country     string   `json:"country,omitempty"`
	HasPhoto    bool     `json:"has_photo,omitempty"`
	OnlineSince int64    `json:"online_since,omitempty"`
	// KnocksFrom lets others see before they try that this person takes
	// no knocks, or only members' knocks. It is empty for "anyone", the
	// usual case, so most cards stay as small as before.
	KnocksFrom KnockPolicy `json:"knocks_from,omitempty"`
	// City is the name of the person's city room, so people can find who
	// is near them tonight. It comes from the address they connect from,
	// is never stored, and is empty when unknown or hidden (HideCity).
	City string `json:"city,omitempty"`
}

// Revealed is a Card plus the sharp photo. PhotoID lets the viewer report
// the photo itself rather than the whole person; the ticket in Photo, not
// the id, is what lets anyone open it.
type Revealed struct {
	Card
	Photo   string `json:"photo_url,omitempty"`
	PhotoID uint64 `json:"photo_id,omitempty"`
}

// Self is what a user sees about themselves, settings included.
type Self struct {
	Revealed
	Email      *string     `json:"email,omitempty"`
	KnocksFrom KnockPolicy `json:"knocks_from"`
	HideGender bool        `json:"hide_gender"`
	HideCity   bool        `json:"hide_city"`
}

func ToCard(u User, onlineSince time.Time) Card {
	c := Card{
		ID:       u.ID,
		Kind:     u.Kind,
		Role:     u.Role,
		Name:     u.Profile.Name,
		Age:      u.Profile.Age,
		Tags:     u.Profile.Tags,
		About:    u.Profile.About,
		Location: u.Profile.Location,
		Country:  u.Country,
	}
	if !u.Settings.HideGender {
		c.Gender = u.Profile.Gender
	}
	if u.Settings.KnocksFrom != KnocksAnyone {
		c.KnocksFrom = u.Settings.KnocksFrom
	}
	c.HasPhoto = u.PhotoKey != nil
	if !onlineSince.IsZero() {
		c.OnlineSince = onlineSince.Unix()
	}
	return c
}

// ToKnown is the card someone sees once a private chat opens: a person who
// hides their gender from strangers shows it to people they talk to.
func ToKnown(u User, onlineSince time.Time) Revealed {
	c := ToCard(u, onlineSince)
	c.Gender = u.Profile.Gender
	return Revealed{Card: c}
}

// ToRevealed adds the photo, for people who have both chosen to get closer.
// The photo has no public URL: photoURL names it for this one viewer
// (a signed ticket), and is ignored when u has no photo.
func ToRevealed(u User, onlineSince time.Time, photoURL string) Revealed {
	r := ToKnown(u, onlineSince)
	if u.PhotoKey != nil && u.PhotoID != nil {
		r.Photo, r.PhotoID = photoURL, *u.PhotoID
	}
	return r
}

func ToSelf(u User) Self {
	var own string
	if u.PhotoID != nil {
		own = mediapath.OwnURL(*u.PhotoID, mediapath.Full)
	}
	return Self{Revealed: ToRevealed(u, time.Time{}, own), Email: u.Email,
		KnocksFrom: u.Settings.KnocksFrom, HideGender: u.Settings.HideGender, HideCity: u.Settings.HideCity}
}
