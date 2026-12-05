package httpx

import (
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestClientIP(t *testing.T) {
	lb := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	for _, tc := range []struct {
		name        string
		behindProxy bool
		trusted     []netip.Prefix
		peer, xff   string
		want        string
	}{
		{"no proxy: the header is ignored", false, nil, "203.0.113.9:4000", "1.2.3.4", "203.0.113.9"},
		{"proxy on this machine", true, nil, "127.0.0.1:4000", "198.51.100.7", "198.51.100.7"},
		{"proxy on this machine, IPv6", true, nil, "[::1]:4000", "198.51.100.7", "198.51.100.7"},
		{"the last entry is the proxy's", true, nil, "127.0.0.1:4000", "1.2.3.4, 198.51.100.7", "198.51.100.7"},
		{"straight to the app's port: a faked header is ignored", true, nil, "203.0.113.9:4000", "1.2.3.4", "203.0.113.9"},
		{"load balancer on a trusted network", true, lb, "10.1.2.3:4000", "198.51.100.7", "198.51.100.7"},
		{"outside the trusted network", true, lb, "11.1.2.3:4000", "1.2.3.4", "11.1.2.3"},
		{"IPv4 on a dual-stack socket", true, lb, "[::ffff:10.1.2.3]:4000", "198.51.100.7", "198.51.100.7"},
		{"trusted proxy without the header", true, nil, "127.0.0.1:4000", "", "127.0.0.1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil)
			r.RemoteAddr = tc.peer
			if tc.xff != "" {
				r.Header.Set("X-Forwarded-For", tc.xff)
			}
			if got := NewIPResolver(tc.behindProxy, tc.trusted)(r); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestParsePrefixes(t *testing.T) {
	got, err := ParsePrefixes(" 10.0.0.0/8, 192.168.1.5 ,fd00::/8,")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"10.0.0.0/8", "192.168.1.5/32", "fd00::/8"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i].String() != want[i] {
			t.Errorf("prefix %d = %s, want %s", i, got[i], want[i])
		}
	}
	if _, err := ParsePrefixes("10.0.0.0/33"); err == nil {
		t.Error("a bad network was accepted")
	}
}
