package auth

import (
	"testing"

	"github.com/v3danth/free-chat/internal/mac"
	"github.com/v3danth/free-chat/internal/user"
)

// The token check runs on every signed-in request and every socket that
// connects; these keep its cost visible.

const benchSecret = "bench-secret-bench-secret-bench-secret"

func BenchmarkTokenVerify(b *testing.B) {
	tokens := NewTokens(benchSecret)
	tok, err := tokens.Issue(user.User{ID: 7_123_456_789_012, TokenVersion: 3})
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, _, err := tokens.verify(tok); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkTokenIssue(b *testing.B) {
	tokens := NewTokens(benchSecret)
	u := user.User{ID: 7_123_456_789_012, TokenVersion: 3}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := tokens.Issue(u); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkHashIP(b *testing.B) {
	s := &Service{ipKey: mac.New([]byte(benchSecret))}
	b.ReportAllocs()
	for b.Loop() {
		s.HashIP("203.0.113.9")
	}
}
