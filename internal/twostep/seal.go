package twostep

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"

	"github.com/v3danth/free-chat/internal/mac"
)

// sealedPrefix marks a secret stored encrypted. A row without it is from
// before sealing and is read as plain text.
const sealedPrefix = "v1:"

var errBadSeal = errors.New("two-step secret does not open with this server's key")

// sealer encrypts secrets at rest (AES-256-GCM), so a copy of the
// database file alone cannot make staff codes. The key comes from the
// server secret: changing JWT_SECRET means every staff member sets up
// two-step again (an admin resets them).
type sealer struct{ aead cipher.AEAD }

func newSealer(serverSecret string) *sealer {
	var key [mac.Size]byte
	mac.New([]byte(serverSecret)).Tag(&key, []byte("twostep:seal:v1"))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		panic(err) // a 32-byte key is always valid
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		panic(err) // AES always has a GCM mode
	}
	return &sealer{aead: aead}
}

// seal is the stored form of secret. userID is bound in as extra data, so
// a secret copied onto another person's row does not open.
func (s *sealer) seal(secret string, userID uint64) (string, error) {
	nonce := make([]byte, s.aead.NonceSize(), s.aead.NonceSize()+len(secret)+s.aead.Overhead())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	out := s.aead.Seal(nonce, nonce, []byte(secret), boundTo(userID))
	return sealedPrefix + base64.RawStdEncoding.EncodeToString(out), nil
}

// open reverses seal.
func (s *sealer) open(stored string, userID uint64) (string, error) {
	enc, ok := strings.CutPrefix(stored, sealedPrefix)
	if !ok {
		return stored, nil
	}
	raw, err := base64.RawStdEncoding.DecodeString(enc)
	if err != nil || len(raw) < s.aead.NonceSize() {
		return "", errBadSeal
	}
	n := s.aead.NonceSize()
	plain, err := s.aead.Open(nil, raw[:n], raw[n:], boundTo(userID))
	if err != nil {
		return "", errBadSeal
	}
	return string(plain), nil
}

func boundTo(userID uint64) []byte {
	var b [8]byte
	for i := range b {
		b[i] = byte(userID >> (8 * i))
	}
	return b[:]
}
