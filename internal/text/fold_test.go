package text

import (
	"testing"
	"unicode"
)

func TestFold(t *testing.T) {
	tests := []struct {
		a, b string
		same bool
	}{
		{"sec2oju86", "s\u00e9c2oju86", true},  // precomposed accent
		{"sec2oju86", "se\u0301c2oju86", true}, // combining accent
		{"Rene", "REN\u00c9", true},
		{"strasse", "Stra\u00dfe", true}, // German sharp s
		{"admin", "\uff41dmin", true},    // full-width a
		{"Zo\u00eb", "zoe", true},
		{"rene", "renee", false},
		{"ravi", "ravi_", false},
		{"asha", "\u0430sha", false},                                    // Cyrillic a: MySQL keeps scripts apart too
		{"\u0905\u092e\u093f\u0924", "\u0905\u092e\u0940\u0924", false}, // Hindi: different vowel signs
		{"\u0905\u092e\u093f\u0924", "\u0905\u092e\u093f\u0924", true},
	}
	for _, tt := range tests {
		if got := Fold(tt.a) == Fold(tt.b); got != tt.same {
			t.Errorf("Fold(%q) == Fold(%q) is %v, want %v", tt.a, tt.b, got, tt.same)
		}
	}
}

func TestAppendSkeleton(t *testing.T) {
	tests := []struct{ in, want string }{
		{"Snap", "snap"},
		{"sn\u200bap", "snap"},               // zero-width space
		{"s\u200dn\u00adap", "snap"},         // joiner and soft hyphen
		{"\uff53\uff4e\uff41\uff50", "snap"}, // full-width
		{"\u0455n\u0430\u0440", "snap"},      // Cyrillic look-alikes
		{"\u0410DMIN", "admin"},              // upper-case Cyrillic A
		{"n1gg3r", "nigger"},
		{"sn@p", "snap"},
		{"cr\u00e8me", "creme"},
		{"\U0001d42c\U0001d427\U0001d41a\U0001d429", "snap"}, // mathematical bold
		// Hindi keeps its vowel signs.
		{"\u0915\u092e\u0940\u0928\u093e", "\u0915\u092e\u0940\u0928\u093e"},
		{"\u043f\u0440\u0438\u0432\u0435\u0442", "\u043fp\u0438bet"}, // Russian folds only look-alikes
	}
	for _, tt := range tests {
		if got := string(AppendSkeleton(nil, tt.in)); got != tt.want {
			t.Errorf("AppendSkeleton(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestAppendSqueezed(t *testing.T) {
	tests := []struct{ in, want string }{
		{"niggerrr", "niger"},
		{"snaaap", "snap"},
		{"", ""},
		{"\u0915\u0915\u092e", "\u0915\u092e"},
	}
	for _, tt := range tests {
		if got := string(AppendSqueezed(nil, []byte(tt.in))); got != tt.want {
			t.Errorf("AppendSqueezed(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestAppendSkeletonDoesNotAllocate(t *testing.T) {
	var buf [64]byte
	words := []string{"hello", "\u0915\u092e\u0940\u0928\u093e", "\uff53\uff4e\uff41\uff50", "cr\u00e8me"}
	allocs := testing.AllocsPerRun(100, func() {
		for _, w := range words {
			AppendSkeleton(buf[:0], w)
		}
	})
	if allocs != 0 {
		t.Errorf("AppendSkeleton allocated %v times per run", allocs)
	}
}

// mayBeFormat may only rule out runes that are not format characters.
func TestMayBeFormatKeepsEveryFormatCharacter(t *testing.T) {
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if unicode.Is(unicode.Cf, r) && !mayBeFormat(r) {
			t.Fatalf("mayBeFormat(%U) = false for a format character", r)
		}
	}
}
