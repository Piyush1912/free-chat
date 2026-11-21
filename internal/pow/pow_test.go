package pow

import (
	"strconv"
	"testing"
	"time"
)

var now = time.Unix(1_800_000_000, 0)

func solve(c Challenge) string {
	for n := 0; ; n++ {
		if s := strconv.Itoa(n); Solves(c.Token, s, c.Difficulty) {
			return s
		}
	}
}

func TestVerify(t *testing.T) {
	s := NewIssuer([]byte("key"), 8, time.Minute)
	c := s.Issue(now)
	nonce := solve(c)
	if err := s.Verify(c.Token, nonce, now); err != nil {
		t.Fatalf("valid solution: %v", err)
	}
	if err := s.Verify(c.Token, nonce, now); err != ErrInvalid {
		t.Errorf("reused solution: %v, want ErrInvalid", err)
	}

	c2 := s.Issue(now)
	other := NewIssuer([]byte("other"), 8, time.Minute).Issue(now)
	tests := []struct {
		name         string
		token, nonce string
		at           time.Time
		want         error
	}{
		{"missing", "", "1", now, ErrMissing},
		{"expired", c2.Token, solve(c2), now.Add(time.Minute), ErrMissing},
		{"wrong key", other.Token, solve(other), now, ErrInvalid},
		{"not base64", "!!!", "1", now, ErrInvalid},
		{"wrong nonce", c2.Token, "not-it", now, ErrInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := s.Verify(tt.token, tt.nonce, tt.at); err != tt.want {
				t.Errorf("Verify = %v, want %v", err, tt.want)
			}
		})
	}
}

// The browser worker and the server must agree on the hash; this pins one
// known answer so web/pow-worker.js can be checked against the same pair.
func TestSolvesKnownAnswer(t *testing.T) {
	// sha256("drift:8") = 00cb35c8...; no smaller nonce has a zero first byte.
	if !Solves("drift", "8", 8) || Solves("drift", "8", 9) {
		t.Error(`"drift" + "8" should solve 8 bits and no more`)
	}
	for n := range 8 {
		if Solves("drift", strconv.Itoa(n), 8) {
			t.Errorf("nonce %d should not solve 8 bits", n)
		}
	}
}
