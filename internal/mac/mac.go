// Package mac makes HMAC-SHA256 tags with one server key, for the session
// token, the photo tickets and the IP hashes. Each of those ran on every
// request and built HMAC from the key every time: seven allocations and
// two extra SHA-256 blocks for a tag over a few dozen bytes. A Key keeps
// HMAC states with the key already loaded and reuses them.
package mac

import (
	"crypto/hmac"
	"crypto/sha256"
	"hash"
	"sync"
)

// Size is the length of a full tag. Callers may keep fewer bytes: 16 (128
// bits) still takes 2^128 guesses to forge.
const Size = sha256.Size

// Key tags data with one secret key. It is safe for concurrent use.
type Key struct {
	states sync.Pool // of *state
}

// state is one HMAC with the key loaded, and room for its output, so a
// tag needs no allocation.
type state struct {
	h   hash.Hash
	out [Size]byte
}

// New makes a Key from secret.
func New(secret []byte) *Key {
	k := &Key{}
	key := append([]byte(nil), secret...) // the caller may reuse its slice
	k.states.New = func() any { return &state{h: hmac.New(sha256.New, key)} }
	return k
}

// Derive is a new Key for one purpose, keyed by HMAC(secret, label), so
// tokens, tickets and IP hashes never share a key even though they come
// from one server secret.
func Derive(secret []byte, label string) *Key {
	var sub [Size]byte
	New(secret).Tag(&sub, []byte(label))
	return New(sub[:])
}

// Tag writes the HMAC-SHA256 of data into out.
func (k *Key) Tag(out *[Size]byte, data []byte) {
	s := k.states.Get().(*state)
	s.h.Reset()
	s.h.Write(data)
	s.h.Sum(s.out[:0])
	*out = s.out
	k.states.Put(s)
}

// Equal reports, in constant time, whether tag is the first len(tag)
// bytes of data's HMAC. An empty tag never matches.
func (k *Key) Equal(tag, data []byte) bool {
	if len(tag) == 0 || len(tag) > Size {
		return false
	}
	var want [Size]byte
	k.Tag(&want, data)
	return hmac.Equal(tag, want[:len(tag)])
}
