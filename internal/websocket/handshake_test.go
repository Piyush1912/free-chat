package websocket

import (
	"net/http/httptest"
	"testing"
)

// Only a failed handshake from Drift's own page is a server failure; the
// capacity monitor counts nothing else.
func TestIsOwnHandshake(t *testing.T) {
	tests := []struct {
		name    string
		upgrade bool
		origin  string
		want    bool
	}{
		{"same origin", true, "https://drift.test", true},
		{"no origin (not a browser)", true, "", true},
		{"other site", true, "https://evil.test", false},
		{"plain GET", false, "", false},
	}
	for _, tt := range tests {
		r := httptest.NewRequest("GET", "https://drift.test/ws", nil)
		if tt.upgrade {
			r.Header.Set("Connection", "Upgrade")
			r.Header.Set("Upgrade", "websocket")
		}
		if tt.origin != "" {
			r.Header.Set("Origin", tt.origin)
		}
		if got := isOwnHandshake(r); got != tt.want {
			t.Errorf("%s: isOwnHandshake = %v, want %v", tt.name, got, tt.want)
		}
	}
}
