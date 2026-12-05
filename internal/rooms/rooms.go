// Package rooms is the list of public chat rooms: the main room, which
// always exists, the rooms admins open and close from the desk, and the
// place rooms (a country, a city) that open by themselves when someone
// from there arrives.
package rooms

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/v3danth/free-chat/internal/apperr"
	"github.com/v3danth/free-chat/internal/text"
)

// Main is the room everyone lands in. It cannot be closed, so there is
// always somewhere to go when another room closes.
const Main uint64 = 1

// MaxLive caps the rooms admins open. Each keeps its last lines in memory
// and is sent to everyone in hello, and a small site splits thin across
// many. Place rooms do not count: each goes only to the people from there.
const MaxLive = 30

const (
	minName = 2
	maxName = 32
	maxSlug = 32
)

type Room struct {
	ID   uint64 `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
	// Place is what a room that opens by itself is for: a country code
	// ("IN"), a country and a city ("IN/Mumbai"), or a tag ("#music").
	// Empty for the main room and the rooms admins open.
	Place string `json:"place,omitempty"`
}

var (
	ErrName     = apperr.New(apperr.Invalid, "a room name is 2 to 32 letters, numbers, spaces or & ' -")
	ErrExists   = apperr.New(apperr.Conflict, "a room with that name is already open")
	ErrNotFound = apperr.New(apperr.NotFound, "that room is not open")
	ErrMain     = apperr.New(apperr.Forbidden, "the main room cannot be closed")
	ErrTooMany  = apperr.New(apperr.Conflict, "close a room before opening another; 30 is the most")
)

var namePattern = regexp.MustCompile(`^[\p{L}\p{M}\p{N} &'-]+$`)

// ParseName tidies an admin's room name: spaces are collapsed, and only
// characters that read well in a room list are allowed. Names must still
// give a slug, so "Cricket" and "cricket!" cannot both be open.
func ParseName(s string) (string, error) {
	name := text.SingleSpaced(s)
	n := utf8.RuneCountInString(name)
	if n < minName || n > maxName || !namePattern.MatchString(name) || slugOf(name) == "" {
		return "", ErrName
	}
	return name, nil
}

// slugOf is the name as the database keys it: lowercase letters and
// numbers joined by single dashes. Two names with the same slug would look
// like the same room in the list, so the slug is unique.
func slugOf(name string) string {
	var b strings.Builder
	b.Grow(len(name))
	dash := false
	for _, r := range strings.ToLower(name) {
		if !unicode.IsLetter(r) && !unicode.IsNumber(r) {
			dash = b.Len() > 0
			continue
		}
		if dash {
			b.WriteByte('-')
			dash = false
		}
		b.WriteRune(r)
	}
	slug := b.String()
	for utf8.RuneCountInString(slug) > maxSlug {
		_, size := utf8.DecodeLastRuneInString(slug)
		slug = slug[:len(slug)-size]
	}
	return strings.TrimSuffix(slug, "-")
}
