// Package anonymizer tells whether an IP belongs to a VPN, proxy, Tor exit
// or hosting provider, so Drift can refuse anonymous networks: a person
// banned here should not be back a minute later on a fresh address.
//
// The lists are public and refreshed daily (see Sources). Nothing about a
// visitor is sent anywhere: lookups run against files on the server.
package anonymizer

import (
	"bufio"
	"io"
	"net/netip"
	"slices"
	"strings"
)

// Ranges is an immutable set of IP ranges with O(log n) lookup.
type Ranges struct {
	r []span // sorted by lo, never overlapping
}

type span struct{ lo, hi netip.Addr }

// ParseRanges reads one IP or CIDR per line. Blank lines and lines
// starting with # are skipped; anything after the first comma or space is
// ignored, which also reads Apple's CSV (prefix,country,region,city).
// Lines that do not parse are skipped: one bad entry upstream must not
// switch a whole list off.
func ParseRanges(r io.Reader) (Ranges, error) {
	var spans []span
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' {
			continue
		}
		if i := strings.IndexAny(line, ", \t"); i >= 0 {
			line = line[:i]
		}
		if s, ok := spanOf(line); ok {
			spans = append(spans, s)
		}
	}
	if err := sc.Err(); err != nil {
		return Ranges{}, err
	}
	return Ranges{r: merged(spans)}, nil
}

func spanOf(field string) (span, bool) {
	if !strings.Contains(field, "/") {
		a, err := netip.ParseAddr(field)
		return span{a.Unmap(), a.Unmap()}, err == nil
	}
	p, err := netip.ParsePrefix(field)
	if err != nil {
		return span{}, false
	}
	p = p.Masked()
	return span{p.Addr().Unmap(), lastAddr(p)}, true
}

// lastAddr is the highest address in p.
func lastAddr(p netip.Prefix) netip.Addr {
	a := p.Addr().Unmap()
	b := a.AsSlice()
	for i := p.Bits(); i < len(b)*8; i++ {
		b[i/8] |= 0x80 >> (i % 8)
	}
	last, _ := netip.AddrFromSlice(b)
	return last
}

// merged sorts spans and joins overlapping or touching ones, so a lookup
// needs only the one span that starts at or before the address.
func merged(spans []span) []span {
	slices.SortFunc(spans, func(a, b span) int { return a.lo.Compare(b.lo) })
	out := spans[:0]
	for _, s := range spans {
		if n := len(out); n > 0 && out[n-1].lo.BitLen() == s.lo.BitLen() && !out[n-1].hi.Next().Less(s.lo) {
			if out[n-1].hi.Less(s.hi) {
				out[n-1].hi = s.hi
			}
			continue
		}
		out = append(out, s)
	}
	return slices.Clip(out)
}

// Contains reports whether a is in any range.
func (rs Ranges) Contains(a netip.Addr) bool {
	a = a.Unmap()
	i, found := slices.BinarySearchFunc(rs.r, a, func(s span, a netip.Addr) int { return s.lo.Compare(a) })
	if found {
		return true
	}
	if i == 0 {
		return false
	}
	s := rs.r[i-1]
	return s.lo.BitLen() == a.BitLen() && !s.hi.Less(a)
}

// Len is the number of ranges after merging.
func (rs Ranges) Len() int { return len(rs.r) }
