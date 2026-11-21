package text

import "testing"

func TestClean(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"plain", "hello there", "hello there"},
		{"newline stays", "line one\nline two", "line one\nline two"},
		{"right-to-left override", "hi \u202etxt.exe", "hi txt.exe"},
		{"bidi isolates", "a\u2066b\u2069c", "abc"},
		{"NUL and escape", "a\x00b\x1bc", "abc"},
		{"carriage return", "a\r\nb", "a\nb"},
		{"zero-width space", "a\u200bb", "ab"},
		{"byte order mark", "\ufeffhi", "hi"},
		{"emoji family keeps joiners", "\U0001F468\u200d\U0001F469\u200d\U0001F467", "\U0001F468\u200d\U0001F469\u200d\U0001F467"},
		{"heart on fire", "\u2764\ufe0f\u200d\U0001F525", "\u2764\ufe0f\u200d\U0001F525"},
		{"joiner at the edge", "\u200dhi\u200d", "hi"},
		{"joiner beside a space", "a \u200d b", "a  b"},
		{"Hindi half form", "\u0915\u094d\u200d\u0937", "\u0915\u094d\u200d\u0937"},
		{"England flag", "\U0001F3F4\U000E0067\U000E0062\U000E0065\U000E006E\U000E0067\U000E007F", "\U0001F3F4\U000E0067\U000E0062\U000E0065\U000E006E\U000E0067\U000E007F"},
		{"stray tag characters", "hi\U000E0067", "hi"},
		{"Hindi", "\u0928\u092e\u0938\u094d\u0924\u0947", "\u0928\u092e\u0938\u094d\u0924\u0947"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Clean(tt.in); got != tt.want {
				t.Errorf("Clean(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestCleanKeepsCleanTextWithoutAllocating(t *testing.T) {
	in := "hey everyone \U0001F468\u200d\U0001F469 \u0928\u092e\u0938\u094d\u0924\u0947"
	if allocs := testing.AllocsPerRun(100, func() { Clean(in) }); allocs != 0 {
		t.Errorf("Clean allocated %v times on clean text", allocs)
	}
}
