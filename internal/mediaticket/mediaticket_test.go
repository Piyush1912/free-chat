package mediaticket

import (
	"strings"
	"testing"
	"time"
)

var now = time.Unix(1_800_000_000, 0)

func signer() *Signer { return NewSigner(strings.Repeat("s", 32), 7*24*time.Hour, 24*time.Hour) }

func TestRoundTrip(t *testing.T) {
	s := signer()
	tests := []struct {
		name  string
		token string
		want  Ticket
	}{
		{"room", s.ForRoom(1, 2, 3, false, now), Ticket{Media: 1, Message: 2, Scope: Room, A: 3, Expires: now.Add(7 * 24 * time.Hour)}},
		{"pair once", s.ForPair(4, 5, 6, 7, true, now), Ticket{Media: 4, Message: 5, Scope: Pair, A: 6, B: 7, Once: true, Expires: now.Add(7 * 24 * time.Hour)}},
		{"person", s.ForPerson(8, 9, now), Ticket{Media: 8, Scope: Person, A: 9, Expires: now.Add(24 * time.Hour)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := s.Parse(tt.token, now)
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if !got.Expires.Equal(tt.want.Expires) {
				t.Errorf("Expires = %v, want %v", got.Expires, tt.want.Expires)
			}
			got.Expires, tt.want.Expires = time.Time{}, time.Time{}
			if got != tt.want {
				t.Errorf("Parse = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestParseRejects(t *testing.T) {
	s := signer()
	good := s.ForPair(1, 2, 3, 4, true, now)
	flipped := []byte(good)
	flipped[5] ^= 1
	other := NewSigner(strings.Repeat("x", 32), time.Hour, time.Hour).ForPair(1, 2, 3, 4, true, now)

	tests := []struct {
		name  string
		token string
		at    time.Time
	}{
		{"tampered", string(flipped), now},
		{"other key", other, now},
		{"expired", good, now.Add(7 * 24 * time.Hour)},
		{"empty", "", now},
		{"truncated", good[:len(good)-1], now},
		{"not base64", strings.Repeat("!", len(good)), now},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := s.Parse(tt.token, tt.at); err != ErrInvalid {
				t.Errorf("Parse = %v, want ErrInvalid", err)
			}
		})
	}
}

func TestAdmits(t *testing.T) {
	tests := []struct {
		name   string
		t      Ticket
		viewer uint64
		want   bool
	}{
		{"room anyone", Ticket{Scope: Room, A: 1}, 42, true},
		{"room needs sign in", Ticket{Scope: Room, A: 1}, 0, false},
		{"pair a", Ticket{Scope: Pair, A: 1, B: 2}, 1, true},
		{"pair b", Ticket{Scope: Pair, A: 1, B: 2}, 2, true},
		{"pair stranger", Ticket{Scope: Pair, A: 1, B: 2}, 3, false},
		{"person self", Ticket{Scope: Person, A: 7}, 7, true},
		{"person other", Ticket{Scope: Person, A: 7}, 8, false},
		{"unknown scope", Ticket{Scope: 9, A: 7}, 7, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.t.Admits(tt.viewer); got != tt.want {
				t.Errorf("Admits(%d) = %v, want %v", tt.viewer, got, tt.want)
			}
		})
	}
}

func BenchmarkSign(b *testing.B) {
	s := signer()
	b.ReportAllocs()
	for b.Loop() {
		s.ForRoom(1, 2, 3, false, now)
	}
}

func BenchmarkParse(b *testing.B) {
	s := signer()
	token := s.ForRoom(1, 2, 3, false, now)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := s.Parse(token, now); err != nil {
			b.Fatal(err)
		}
	}
}
