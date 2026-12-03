// Package anonymizer tells whether an IP belongs to a VPN, proxy, Tor exit
// or hosting provider, so Drift can refuse anonymous networks: a person
// banned here should not be back a minute later on a fresh address.
//
// The lists are public and refreshed daily (see Sources). Nothing about a
// visitor is sent anywhere: lookups run against files on the server.
package anonymizer

import (
	"bufio"
	"cmp"
	"encoding/binary"
	"io"
	"net/netip"
	"slices"
	"strings"
)

// Ranges is an immutable set of IP ranges with O(log n) lookup.
//
// Lists run to hundreds of thousands of lines, so ranges are stored
// packed, as Redis packs small sets: an IPv4 range is one uint64 (first
// address in the high 32 bits, last in the low 32), 8 bytes where a pair
// of netip.Addr takes 48; an IPv6 range is two 128-bit numbers. Sorted
// packed values still binary-search, and the slices are exactly as long
// as the merged list. 48,688 real ranges went from 16.7 MB to under 1 MB.
type Ranges struct {
	v4 []uint64 // first<<32 | last, sorted, never overlapping
	v6 []span6  // sorted by first, never overlapping
}

// span is a range while parsing; Ranges keeps the packed forms.
type span struct{ lo, hi netip.Addr }

// u128 is an IPv6 address as a number.
type u128 struct{ hi, lo uint64 }

func (a u128) compare(b u128) int {
	if c := cmp.Compare(a.hi, b.hi); c != 0 {
		return c
	}
	return cmp.Compare(a.lo, b.lo)
}

type span6 struct{ first, last u128 }

func v4Of(a netip.Addr) uint32 {
	b := a.As4()
	return binary.BigEndian.Uint32(b[:])
}

func v6Of(a netip.Addr) u128 {
	b := a.As16()
	return u128{binary.BigEndian.Uint64(b[:8]), binary.BigEndian.Uint64(b[8:])}
}

// packed copies merged spans into exact-length packed slices, so the
// parse buffer (one entry per input line) can be freed.
func packed(spans []span) Ranges {
	n4 := 0
	for _, s := range spans {
		if s.lo.Is4() {
			n4++
		}
	}
	rs := Ranges{v4: make([]uint64, 0, n4), v6: make([]span6, 0, len(spans)-n4)}
	for _, s := range spans {
		if s.lo.Is4() {
			rs.v4 = append(rs.v4, uint64(v4Of(s.lo))<<32|uint64(v4Of(s.hi)))
		} else {
			rs.v6 = append(rs.v6, span6{v6Of(s.lo), v6Of(s.hi)})
		}
	}
	return rs
}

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
	return packed(merged(spans)), nil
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
	return out
}

// Contains reports whether a is in any range.
func (rs Ranges) Contains(a netip.Addr) bool {
	a = a.Unmap()
	if a.Is4() {
		x := v4Of(a)
		// The first packed value past every range starting at or before x.
		i, _ := slices.BinarySearch(rs.v4, uint64(x)<<32|0xFFFFFFFF)
		if i < len(rs.v4) && uint32(rs.v4[i]>>32) == x {
			return true // a range whose last address is the maximum
		}
		return i > 0 && uint32(rs.v4[i-1]) >= x
	}
	x := v6Of(a)
	i, found := slices.BinarySearchFunc(rs.v6, x, func(s span6, x u128) int { return s.first.compare(x) })
	if found {
		return true
	}
	return i > 0 && rs.v6[i-1].last.compare(x) >= 0
}

// Len is the number of ranges after merging.
func (rs Ranges) Len() int { return len(rs.v4) + len(rs.v6) }
