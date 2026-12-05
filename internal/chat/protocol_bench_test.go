package chat

import "testing"

// Every frame a client sends is parsed here first.
func BenchmarkParseCommand(b *testing.B) {
	frames := map[string][]byte{
		"chat":  []byte(`{"type":"chat","room_id":1,"content":"hey everyone, how is the night going?"}`),
		"dm":    []byte(`{"type":"dm","to":7123456789012,"content":"hi there"}`),
		"block": []byte(`{"type":"block","user_id":7123456789012}`),
	}
	for name, raw := range frames {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := parseCommand(raw); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
