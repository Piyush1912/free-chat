// Package mediaticket signs the capability a viewer needs to open an image.
//
// Images have no public URL. When the server sends a message with an image,
// it also sends a ticket that names the image, the message and who may open
// it. The ticket is checked with an HMAC, so opening an image needs no
// database lookup to authorise and never races the background message
// writer. A ticket alone is not enough: the request must also be signed in
// as someone the ticket admits, so a forwarded link opens nothing.
package mediaticket

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"time"

	"github.com/v3danth/free-chat/internal/apperr"
)

// Scope says who a ticket admits.
type Scope uint8

const (
	// Room admits anyone signed in: room messages are public to members.
	Room Scope = iota + 1
	// Pair admits the two people in a private chat.
	Pair
	// Person admits one viewer: a profile photo revealed to someone close.
	Person
)

// Ticket is the signed claim. A and B depend on Scope: the room id, the
// two people in the chat, or the one viewer.
type Ticket struct {
	Media   uint64
	Message uint64 // zero for a profile photo
	Scope   Scope
	A, B    uint64
	Once    bool
	Expires time.Time
}

// Admits reports whether viewer may open the image this ticket names.
func (t Ticket) Admits(viewer uint64) bool {
	switch t.Scope {
	case Room:
		return viewer != 0
	case Pair:
		return viewer == t.A || viewer == t.B
	case Person:
		return viewer == t.A
	}
	return false
}

var ErrInvalid = apperr.New(apperr.NotFound, "image not found")

const (
	version  = 1
	bodyLen  = 3 + 5*8 // version, scope, flags, then media, message, a, b, expires
	macLen   = 16      // 128-bit tag: forging needs 2^128 tries
	flagOnce = 1
)

// Signer mints and checks tickets with one server key.
type Signer struct {
	key []byte
	// messageTTL is how long a message's image stays openable: the data
	// retention, after which the message is gone anyway.
	messageTTL time.Duration
	// personTTL bounds a revealed profile photo; a new one is minted on
	// every reconnect.
	personTTL time.Duration
}

// NewSigner derives the ticket key from the server secret, so tickets and
// session tokens never share a key.
func NewSigner(secret string, messageTTL, personTTL time.Duration) *Signer {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("drift media ticket v1"))
	return &Signer{key: mac.Sum(nil), messageTTL: messageTTL, personTTL: personTTL}
}

// ForRoom is the ticket for an image posted to a room at sentAt.
func (s *Signer) ForRoom(media, message, room uint64, once bool, sentAt time.Time) string {
	return s.Sign(Ticket{Media: media, Message: message, Scope: Room, A: room, Once: once, Expires: sentAt.Add(s.messageTTL)})
}

// ForPair is the ticket for an image sent privately between a and b.
func (s *Signer) ForPair(media, message, a, b uint64, once bool, sentAt time.Time) string {
	return s.Sign(Ticket{Media: media, Message: message, Scope: Pair, A: a, B: b, Once: once, Expires: sentAt.Add(s.messageTTL)})
}

// ForPerson is the ticket for a profile photo revealed to viewer.
func (s *Signer) ForPerson(media, viewer uint64, now time.Time) string {
	return s.Sign(Ticket{Media: media, Scope: Person, A: viewer, Expires: now.Add(s.personTTL)})
}

// Sign encodes t as a URL-safe token.
func (s *Signer) Sign(t Ticket) string {
	var buf [bodyLen + macLen]byte
	buf[0], buf[1] = version, byte(t.Scope)
	if t.Once {
		buf[2] = flagOnce
	}
	binary.BigEndian.PutUint64(buf[3:], t.Media)
	binary.BigEndian.PutUint64(buf[11:], t.Message)
	binary.BigEndian.PutUint64(buf[19:], t.A)
	binary.BigEndian.PutUint64(buf[27:], t.B)
	binary.BigEndian.PutUint64(buf[35:], uint64(t.Expires.Unix()))
	copy(buf[bodyLen:], s.tag(buf[:bodyLen]))
	return base64.RawURLEncoding.EncodeToString(buf[:])
}

// Parse checks token's signature and expiry. Every failure is the same
// not-found error, so a probe learns nothing about why.
func (s *Signer) Parse(token string, now time.Time) (Ticket, error) {
	var buf [bodyLen + macLen]byte
	if base64.RawURLEncoding.DecodedLen(len(token)) != len(buf) {
		return Ticket{}, ErrInvalid
	}
	if n, err := base64.RawURLEncoding.Decode(buf[:], []byte(token)); err != nil || n != len(buf) {
		return Ticket{}, ErrInvalid
	}
	if subtle.ConstantTimeCompare(buf[bodyLen:], s.tag(buf[:bodyLen])) != 1 || buf[0] != version {
		return Ticket{}, ErrInvalid
	}
	t := Ticket{
		Scope:   Scope(buf[1]),
		Once:    buf[2]&flagOnce != 0,
		Media:   binary.BigEndian.Uint64(buf[3:]),
		Message: binary.BigEndian.Uint64(buf[11:]),
		A:       binary.BigEndian.Uint64(buf[19:]),
		B:       binary.BigEndian.Uint64(buf[27:]),
		Expires: time.Unix(int64(binary.BigEndian.Uint64(buf[35:])), 0),
	}
	if !now.Before(t.Expires) {
		return Ticket{}, ErrInvalid
	}
	return t, nil
}

func (s *Signer) tag(body []byte) []byte {
	mac := hmac.New(sha256.New, s.key)
	mac.Write(body)
	return mac.Sum(nil)[:macLen]
}
