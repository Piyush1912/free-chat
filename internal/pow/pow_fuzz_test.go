package pow

import (
	"testing"
	"time"
)

// FuzzVerify sends the entry form's proof, which anyone can forge, to the
// check. It must not panic and must accept nothing. The issuer asks for
// all 256 bits, which no nonce meets, so the only way through would be a
// token whose difficulty byte was lowered without breaking the HMAC.
func FuzzVerify(f *testing.F) {
	s := NewIssuer([]byte("fuzz key"), 255, time.Minute)
	real := s.Issue(now)
	for _, seed := range [][2]string{
		{real.Token, "0"}, {real.Token, "99999999999999999999999999999999"}, {real.Token, ""},
		{"", "1"}, {"AAAA", "1"}, {real.Token + "A", "1"}, {real.Token[:len(real.Token)-2], "1"},
		{"!!!!", "x"}, {real.Token, "\x00"},
	} {
		f.Add(seed[0], seed[1])
	}
	f.Fuzz(func(t *testing.T, token, nonce string) {
		if err := s.Verify(token, nonce, now); err == nil {
			t.Fatalf("accepted forged proof %q/%q", token, nonce)
		}
	})
}

// FuzzSolves checks the leading-zero count is consistent: zero bits are
// always met, more than 256 never, and meeting n bits means meeting n-1,
// so a difficulty never lets through a hash it should not.
func FuzzSolves(f *testing.F) {
	f.Add("challenge", "1", 8)
	f.Add("", "", 0)
	f.Add("x", "y", 256)
	f.Add("x", "y", -1)
	f.Fuzz(func(t *testing.T, token, nonce string, difficulty int) {
		got := Solves(token, nonce, difficulty)
		if difficulty <= 0 && !got {
			t.Fatalf("difficulty %d must always be met", difficulty)
		}
		if difficulty > 256 && got {
			t.Fatalf("difficulty %d can never be met", difficulty)
		}
		if got && difficulty > 0 && !Solves(token, nonce, difficulty-1) {
			t.Fatalf("meets %d bits but not %d", difficulty, difficulty-1)
		}
	})
}
