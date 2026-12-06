// Package pow is a proof-of-work check for sign-ups. The server hands out a
// signed challenge; the browser must find a nonce whose SHA-256 with the
// challenge starts with Difficulty zero bits (about half a second in a
// worker) before it may create a profile. A person never notices it, but a
// script making thousands of profiles pays for every one, and no third
// party ever sees a visitor.
//
// It does not stop a determined bot farm; rate limits, bans and the
// anonymizer guard do the rest.
package pow

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"math/bits"
	"sync"
	"time"

	"github.com/v3danth/free-chat/internal/apperr"
)

// Challenge layout before base64: salt, expiry (unix seconds), difficulty,
// then an HMAC over all of it.
const (
	saltLen  = 16
	bodyLen  = saltLen + 8 + 1
	tokenLen = bodyLen + sha256.Size
)

var (
	ErrMissing = apperr.New(apperr.Invalid, "the page took too long to check you are human, reload and try again")
	ErrInvalid = apperr.New(apperr.Invalid, "the human check failed, reload and try again")
)

// Proof is a solved challenge, as the entry form sends it.
type Proof struct {
	Challenge string `json:"challenge"`
	Nonce     string `json:"nonce"`
}

// Challenge is what the browser solves.
type Challenge struct {
	Token      string `json:"challenge"`
	Difficulty int    `json:"difficulty"`
	Expires    int64  `json:"expires"`
}

// Issuer signs challenges and checks solutions. Each challenge is accepted
// once, so one solution cannot create many profiles.
type Issuer struct {
	key        []byte
	difficulty int
	ttl        time.Duration

	mu   sync.Mutex
	used map[string]time.Time // token -> its expiry
}

// NewIssuer signs with key. difficulty is in leading zero bits (config
// allows 1 to 24; 0 means no issuer at all).
func NewIssuer(key []byte, difficulty int, ttl time.Duration) *Issuer {
	return &Issuer{key: key, difficulty: difficulty, ttl: ttl, used: map[string]time.Time{}}
}

// MaxDifficulty caps a raised challenge at 16 times the default 18-bit
// work, so a real person on a slow phone still gets in during a surge.
const MaxDifficulty = 22

// Issue makes a fresh challenge.
func (s *Issuer) Issue(now time.Time) Challenge {
	return s.IssueHarder(now, 0)
}

// IssueHarder makes a challenge extra bits harder than the configured
// difficulty, for a sign-up surge. Each bit doubles the work; the
// difficulty is signed into the token, so Verify needs no change.
func (s *Issuer) IssueHarder(now time.Time, extra int) Challenge {
	difficulty := min(s.difficulty+max(extra, 0), max(MaxDifficulty, s.difficulty))
	b := make([]byte, tokenLen)
	rand.Read(b[:saltLen])
	exp := now.Add(s.ttl).Unix()
	binary.BigEndian.PutUint64(b[saltLen:], uint64(exp))
	b[saltLen+8] = byte(difficulty)
	copy(b[bodyLen:], s.sign(b[:bodyLen]))
	return Challenge{Token: base64.RawURLEncoding.EncodeToString(b), Difficulty: difficulty, Expires: exp}
}

func (s *Issuer) sign(body []byte) []byte {
	m := hmac.New(sha256.New, s.key)
	m.Write(body)
	return m.Sum(nil)
}

// Verify accepts nonce for token once: the token must be ours, unexpired,
// unused, and SHA-256(token + ":" + nonce) must start with the token's
// difficulty in zero bits.
func (s *Issuer) Verify(token, nonce string, now time.Time) error {
	if token == "" || nonce == "" {
		return ErrMissing
	}
	b, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(b) != tokenLen || len(nonce) > 32 || !hmac.Equal(b[bodyLen:], s.sign(b[:bodyLen])) {
		return ErrInvalid
	}
	exp := time.Unix(int64(binary.BigEndian.Uint64(b[saltLen:])), 0)
	if !now.Before(exp) {
		return ErrMissing
	}
	if !Solves(token, nonce, int(b[saltLen+8])) {
		return ErrInvalid
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for t, e := range s.used {
		if !now.Before(e) {
			delete(s.used, t)
		}
	}
	if _, seen := s.used[token]; seen {
		return ErrInvalid
	}
	s.used[token] = exp
	return nil
}

// Solves reports whether nonce answers token at difficulty bits.
func Solves(token, nonce string, difficulty int) bool {
	sum := sha256.Sum256([]byte(token + ":" + nonce))
	zeros := 0
	for _, x := range sum {
		if x != 0 {
			zeros += bits.LeadingZeros8(x)
			break
		}
		zeros += 8
	}
	return zeros >= difficulty
}
