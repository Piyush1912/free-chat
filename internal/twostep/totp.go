// Package twostep is the second sign-in step for staff: a 6-digit code
// from an authenticator app (RFC 6238, the TOTP standard every app
// supports). A leaked staff password alone can then no longer ban people
// or read reports.
package twostep

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // RFC 6238 apps default to SHA-1 HMAC; it is not used for collision resistance.
	"encoding/base32"
	"encoding/binary"
	"net/url"
	"time"
)

const (
	// stepSeconds and digits are what every authenticator app assumes
	// when the setup link does not say otherwise.
	stepSeconds = 30
	digits      = 6
	// drift lets a code from one step before or after count, for a phone
	// clock a few seconds off (RFC 6238, section 5.2).
	drift = 1
	// secretBytes is 160 bits, the length RFC 4226 recommends.
	secretBytes = 20
)

var encoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewSecret is a fresh random key, written the way apps expect to read it.
func NewSecret() (string, error) {
	key := make([]byte, secretBytes)
	if _, err := rand.Read(key); err != nil {
		return "", err
	}
	return encoding.EncodeToString(key), nil
}

// SetupLink is the otpauth:// address an app reads from a QR code or a
// tap, so nobody has to type the secret.
func SetupLink(issuer, account, secret string) string {
	q := url.Values{"secret": {secret}, "issuer": {issuer}}
	return "otpauth://totp/" + url.PathEscape(issuer+":"+account) + "?" + q.Encode()
}

// step is the 30-second window t falls in.
func step(t time.Time) int64 { return t.Unix() / stepSeconds }

// codeAt is the code an app shows during step s (RFC 4226, section 5.3).
func codeAt(key []byte, s int64) uint32 {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(s))
	mac := hmac.New(sha1.New, key)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	return (binary.BigEndian.Uint32(sum[offset:]) & 0x7fffffff) % 1_000_000
}

// matchingStep is the step whose code equals code, within drift of now,
// and later than used (the last step already accepted, so a code seen
// over someone's shoulder cannot be used twice). ok is false otherwise.
func matchingStep(secret, code string, now time.Time, used int64) (s int64, ok bool) {
	want, valid := parseCode(code)
	key, err := encoding.DecodeString(secret)
	if !valid || err != nil {
		return 0, false
	}
	at := step(now)
	for s := at - drift; s <= at+drift; s++ {
		if s > used && hmac.Equal(codeBytes(codeAt(key, s)), codeBytes(want)) {
			return s, true
		}
	}
	return 0, false
}

// parseCode reads exactly six digits; apps sometimes show "123 456", so
// one space in the middle is allowed.
func parseCode(code string) (uint32, bool) {
	var n uint32
	seen := 0
	for i := 0; i < len(code); i++ {
		c := code[i]
		switch {
		case c >= '0' && c <= '9':
			n = n*10 + uint32(c-'0')
			seen++
		case c == ' ' && seen == digits/2:
		default:
			return 0, false
		}
	}
	return n, seen == digits
}

// codeBytes lets hmac.Equal compare codes in constant time.
func codeBytes(c uint32) []byte {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], c)
	return b[:]
}
