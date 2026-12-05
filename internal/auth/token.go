package auth

import (
	"encoding/base64"
	"encoding/binary"
	"errors"
	"math"
	"time"

	"github.com/v3danth/free-chat/internal/apperr"
	"github.com/v3danth/free-chat/internal/mac"
	"github.com/v3danth/free-chat/internal/user"
)

// A session token is 33 bytes, sent as 44 URL-safe base64 characters:
//
//	format (1) | user id (8) | token version (4) | expires, Unix seconds (4) | tag (16)
//
// The tag is HMAC-SHA256 of the first 17 bytes, cut to 128 bits, as the
// photo tickets do (internal/mediaticket). It replaced a JWT: 166
// characters on every request and socket, two JSON documents and 42
// allocations to check (BenchmarkTokenVerify). Role and profile are
// deliberately absent: they are read fresh from the database.
const (
	tokenTTL    = 24 * time.Hour
	tokenFormat = 1
	tokenBody   = 1 + 8 + 4 + 4
	tokenTag    = 16
	tokenLen    = tokenBody + tokenTag
)

// tokenEncoding is strict. 33 bytes are exactly 44 characters, with no
// spare bits, and the decoder skips newlines even when strict, which the
// exact length check in verifyAt rules out: a token has one spelling.
var tokenEncoding = base64.RawURLEncoding.Strict()

var tokenChars = tokenEncoding.EncodedLen(tokenLen)

var (
	ErrInvalidToken = apperr.New(apperr.Unauthorized, "invalid or expired token")
	errTokenExpiry  = errors.New("token expiry past 2106")
)

type Tokens struct {
	key *mac.Key
}

// NewTokens derives the token key from the server secret, so tokens never
// share a key with the photo tickets or the IP hashes.
func NewTokens(secret string) Tokens {
	return Tokens{key: mac.Derive([]byte(secret), "drift session token v1")}
}

func (t Tokens) Issue(u user.User) (string, error) {
	return t.issueAt(u, time.Now())
}

func (t Tokens) issueAt(u user.User, now time.Time) (string, error) {
	expires := now.Add(tokenTTL).Unix()
	if expires > math.MaxUint32 {
		return "", errTokenExpiry
	}
	var b [tokenLen]byte
	b[0] = tokenFormat
	binary.BigEndian.PutUint64(b[1:], u.ID)
	binary.BigEndian.PutUint32(b[9:], u.TokenVersion)
	binary.BigEndian.PutUint32(b[13:], uint32(expires))
	var tag [mac.Size]byte
	t.key.Tag(&tag, b[:tokenBody])
	copy(b[tokenBody:], tag[:tokenTag])
	return tokenEncoding.EncodeToString(b[:]), nil
}

// verify returns the user id and token version a valid token carries.
func (t Tokens) verify(raw string) (uint64, uint32, error) {
	return t.verifyAt(raw, time.Now())
}

// verifyAt checks the tag before it reads any field: until then every
// byte is the client's.
func (t Tokens) verifyAt(raw string, now time.Time) (uint64, uint32, error) {
	if len(raw) != tokenChars {
		return 0, 0, ErrInvalidToken
	}
	var b [tokenLen]byte
	if n, err := tokenEncoding.Decode(b[:], []byte(raw)); err != nil || n != tokenLen {
		return 0, 0, ErrInvalidToken
	}
	if b[0] != tokenFormat || !t.key.Equal(b[tokenBody:], b[:tokenBody]) {
		return 0, 0, ErrInvalidToken
	}
	id := binary.BigEndian.Uint64(b[1:])
	version := binary.BigEndian.Uint32(b[9:])
	expires := int64(binary.BigEndian.Uint32(b[13:]))
	if id == 0 || now.Unix() >= expires {
		return 0, 0, ErrInvalidToken
	}
	return id, version, nil
}
