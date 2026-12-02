package rooms

import (
	"errors"
	"testing"
)

func TestParseName(t *testing.T) {
	tests := []struct {
		in, want string
		ok       bool
	}{
		{"  Cricket  ", "Cricket", true},
		{"Late   night", "Late night", true},
		{"Rock & Roll", "Rock & Roll", true},
		{"Hindi-Urdu", "Hindi-Urdu", true},
		{"日本語", "日本語", true},
		{"x", "", false},
		{"", "", false},
		{"- &", "", false}, // no letters, so no slug
		{"<b>bold</b>", "", false},
		{"a room name that is far too long to fit", "", false},
	}
	for _, tt := range tests {
		got, err := ParseName(tt.in)
		if tt.ok != (err == nil) || got != tt.want {
			t.Errorf("ParseName(%q) = %q, %v; want %q, ok=%v", tt.in, got, err, tt.want, tt.ok)
		}
		if err != nil && !errors.Is(err, ErrName) {
			t.Errorf("ParseName(%q) error = %v, want ErrName", tt.in, err)
		}
	}
}

func TestSlugOf(t *testing.T) {
	tests := map[string]string{
		"Main Room":                              "main-room",
		"Rock & Roll":                            "rock-roll",
		"  Late -- night ":                       "late-night",
		"Cricket":                                "cricket",
		"日本語 Chat":                               "日本語-chat",
		"abcdefghijklmnop qrstuvwxyz 0123456789": "abcdefghijklmnop-qrstuvwxyz-0123",
		"abcdefghijklmnopqrstuvwxyzabcde f":      "abcdefghijklmnopqrstuvwxyzabcde",
	}
	for in, want := range tests {
		if got := slugOf(in); got != want {
			t.Errorf("slugOf(%q) = %q, want %q", in, got, want)
		}
	}
}
