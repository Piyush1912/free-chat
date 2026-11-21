package anonymizer

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRanges(t *testing.T) {
	r, err := ParseRanges(strings.NewReader(`# comment
10.0.0.0/8
171.25.193.25
192.0.2.0/25
192.0.2.128/25
172.224.226.0/27,GB,GB-EN,London,
2a02:26f7::/32,US,,,
not an ip
`))
	if err != nil {
		t.Fatal(err)
	}
	// The two halves of 192.0.2.0/24 touch and merge into one range.
	if r.Len() != 5 {
		t.Errorf("Len = %d, want 5", r.Len())
	}
	tests := []struct {
		ip   string
		want bool
	}{
		{"10.0.0.0", true}, {"10.255.255.255", true}, {"11.0.0.0", false}, {"9.255.255.255", false},
		{"171.25.193.25", true}, {"171.25.193.26", false},
		{"192.0.2.200", true}, {"192.0.3.0", false},
		{"172.224.226.31", true}, {"172.224.226.32", false},
		{"2a02:26f7:1::1", true}, {"2a02:26f8::", false},
		{"::ffff:171.25.193.25", true}, // IPv4-mapped IPv6
	}
	for _, tt := range tests {
		if got := r.Contains(netip.MustParseAddr(tt.ip)); got != tt.want {
			t.Errorf("Contains(%s) = %v, want %v", tt.ip, got, tt.want)
		}
	}
}

func TestGuard(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name+".txt"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("vpn", "203.0.113.0/24\n8.8.0.0/16\n")
	write("relay", "203.0.113.64/26\n")
	g := NewGuard(dir, []Source{{Name: "vpn"}, {Name: "relay", Exempt: true}, {Name: "missing"}})
	if g.IsAnonymous("203.0.113.5") {
		t.Fatal("nothing is blocked before Load")
	}
	if err := g.Load(); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		ip   string
		want bool
	}{
		{"203.0.113.5", true},
		{"203.0.113.70", false}, // exempt wins
		{"198.51.100.1", false},
		{"127.0.0.1", false}, {"192.168.1.10", false}, {"::1", false},
		{"garbage", false},
	}
	for _, tt := range tests {
		if got := g.IsAnonymous(tt.ip); got != tt.want {
			t.Errorf("IsAnonymous(%s) = %v, want %v", tt.ip, got, tt.want)
		}
	}
}

// A failed download keeps the list already on disk.
func TestRefreshKeepsOldListOnFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/good" {
			w.Write([]byte("198.51.100.0/24\n"))
			return
		}
		http.Error(w, "down", http.StatusBadGateway)
	}))
	defer srv.Close()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "old.txt"), []byte("203.0.113.0/24\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	g := NewGuard(dir, []Source{{Name: "good", URL: srv.URL + "/good"}, {Name: "old", URL: srv.URL + "/down"}})
	if err := g.Refresh(t.Context(), srv.Client()); err == nil {
		t.Error("Refresh should report the failed list")
	}
	if !g.IsAnonymous("198.51.100.9") || !g.IsAnonymous("203.0.113.9") {
		t.Error("both the new and the kept list should be in force")
	}
}
