package auth

import (
	"encoding/binary"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/mac"
	"github.com/v3danth/free-chat/internal/user"
)

var testNow = time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)

func TestTokenRoundTrip(t *testing.T) {
	tokens := NewTokens(benchSecret)
	tok, err := tokens.issueAt(user.User{ID: 7_123_456_789_012, TokenVersion: 3}, testNow)
	if err != nil {
		t.Fatal(err)
	}
	if len(tok) != 44 {
		t.Errorf("token is %d characters, want 44", len(tok))
	}
	id, version, err := tokens.verifyAt(tok, testNow.Add(time.Hour))
	if err != nil || id != 7_123_456_789_012 || version != 3 {
		t.Fatalf("verify = %d, %d, %v", id, version, err)
	}
}

// signed builds a token from body bytes with a valid tag, to test the
// checks that come after the tag.
func signed(tokens Tokens, body [tokenBody]byte) string {
	var b [tokenLen]byte
	copy(b[:], body[:])
	var tag [mac.Size]byte
	tokens.key.Tag(&tag, b[:tokenBody])
	copy(b[tokenBody:], tag[:tokenTag])
	return tokenEncoding.EncodeToString(b[:])
}

func bodyOf(format byte, id uint64, version, expires uint32) [tokenBody]byte {
	var b [tokenBody]byte
	b[0] = format
	binary.BigEndian.PutUint64(b[1:], id)
	binary.BigEndian.PutUint32(b[9:], version)
	binary.BigEndian.PutUint32(b[13:], expires)
	return b
}

func TestTokenRejects(t *testing.T) {
	tokens := NewTokens(benchSecret)
	good, _ := tokens.issueAt(user.User{ID: 42, TokenVersion: 1}, testNow)
	later := uint32(testNow.Add(time.Hour).Unix())
	flip := func(i int) string {
		b := []byte(good)
		b[i] = map[bool]byte{true: 'A', false: 'B'}[b[i] != 'A']
		return string(b)
	}
	other, _ := NewTokens("another secret, another server.....").issueAt(user.User{ID: 42, TokenVersion: 1}, testNow)
	for _, tc := range []struct{ name, token string }{
		{"empty", ""},
		{"too short", good[:43]},
		{"too long", good + "A"},
		{"body changed", flip(3)},
		{"tag changed", flip(40)},
		{"not base64", good[:20] + "!" + good[21:]},
		{"a newline in place of a character", good[:20] + "\n" + good[21:]},
		{"signed by another key", other},
		{"unknown format", signed(tokens, bodyOf(2, 42, 1, later))},
		{"user id 0", signed(tokens, bodyOf(tokenFormat, 0, 1, later))},
		{"expired", signed(tokens, bodyOf(tokenFormat, 42, 1, uint32(testNow.Unix())))},
	} {
		if _, _, err := tokens.verifyAt(tc.token, testNow); err != ErrInvalidToken {
			t.Errorf("%s: err = %v, want ErrInvalidToken", tc.name, err)
		}
	}
}

// FuzzTokenOneCharacter changes one character of a valid token: no change
// may ever pass, and nothing may panic.
func FuzzTokenOneCharacter(f *testing.F) {
	tokens := NewTokens(benchSecret)
	good, _ := tokens.issueAt(user.User{ID: 42, TokenVersion: 1}, testNow)
	f.Add(uint8(0), byte('B'))
	f.Add(uint8(43), byte('_'))
	f.Fuzz(func(t *testing.T, at uint8, c byte) {
		b := []byte(good)
		b[int(at)%len(b)] = c
		if string(b) == good {
			return
		}
		if _, _, err := tokens.verifyAt(string(b), testNow); err == nil {
			t.Fatalf("a changed token %q passed", b)
		}
	})
}
