package httpx

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// IPResolver returns the client IP for a request.
type IPResolver func(*http.Request) string

// NewIPResolver finds the client's address. Behind a reverse proxy the
// socket's address is the proxy's, and the client's is the last entry of
// X-Forwarded-For, the one the proxy appended. Anyone can send that
// header, so it is believed only from a trusted proxy: one on this machine
// (a loopback address) or one in trusted, such as a load balancer's
// private network. From anyone else the socket address is the only truth,
// so connecting to the app's port directly cannot fake an address and slip
// past IP bans, the VPN block or the sign-up limits.
func NewIPResolver(behindProxy bool, trusted []netip.Prefix) IPResolver {
	return func(r *http.Request) string {
		peer := socketIP(r)
		if behindProxy && isTrustedProxy(peer, trusted) {
			if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
				return lastForwarded(xff)
			}
		}
		return peer
	}
}

// socketIP is the address the connection comes from.
func socketIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// isTrustedProxy reports whether ip is a proxy whose X-Forwarded-For
// counts: on this machine, or inside one of trusted.
func isTrustedProxy(ip string, trusted []netip.Prefix) bool {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	addr = addr.Unmap() // an IPv4 peer on a dual-stack socket arrives as ::ffff:a.b.c.d
	if addr.IsLoopback() {
		return true
	}
	for _, p := range trusted {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

// lastForwarded is the last address in an X-Forwarded-For list. It runs
// on every request, so it slices instead of splitting the whole list.
func lastForwarded(xff string) string {
	if i := strings.LastIndexByte(xff, ','); i >= 0 {
		xff = xff[i+1:]
	}
	return strings.TrimSpace(xff)
}

// ParsePrefixes reads a comma-separated list of networks ("10.0.0.0/8")
// or single addresses ("192.168.1.5"), for TRUSTED_PROXIES.
func ParsePrefixes(s string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for part := range strings.SplitSeq(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if !strings.Contains(part, "/") {
			addr, err := netip.ParseAddr(part)
			if err != nil {
				return nil, err
			}
			out = append(out, netip.PrefixFrom(addr, addr.BitLen()))
			continue
		}
		p, err := netip.ParsePrefix(part)
		if err != nil {
			return nil, err
		}
		out = append(out, p.Masked())
	}
	return out, nil
}
