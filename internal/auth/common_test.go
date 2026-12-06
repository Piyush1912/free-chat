package auth

import (
	"errors"
	"testing"
)

func TestCommonPasswordsAreRefused(t *testing.T) {
	for _, pw := range []string{"password1", "PASSWORD1", "12345678", "iloveyou"} {
		if err := checkPassword(pw); !errors.Is(err, errCommonPassword) {
			t.Errorf("%q: %v, want errCommonPassword", pw, err)
		}
	}
	for _, pw := range []string{"tangerine-otter-91", "a-good-password"} {
		if err := checkPassword(pw); err != nil {
			t.Errorf("%q refused: %v", pw, err)
		}
	}
	if err := checkPassword("short"); !errors.Is(err, errPassword) {
		t.Errorf("short: %v", err)
	}
}

// BenchmarkIsCommonPassword is the cost each sign-up pays: one map lookup
// after the list is built once.
func BenchmarkIsCommonPassword(b *testing.B) {
	isCommonPassword("warm-up")
	for b.Loop() {
		isCommonPassword("Tangerine-Otter-91")
	}
}
