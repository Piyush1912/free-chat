package anonymizer

import (
	"encoding/binary"
	"math/rand/v2"
	"net/netip"
	"os"
	"runtime"
	"strings"
	"testing"
)

// TestRangesMemory reports the heap the real lists hold once loaded. It
// needs the downloaded lists in data/anonymizer, so it skips without them.
func TestRangesMemory(t *testing.T) {
	names := []string{"tor", "vpn", "datacenter", "private-relay"}
	var kept []Ranges
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	for _, name := range names {
		f, err := os.Open("../../data/anonymizer/" + name + ".txt")
		if err != nil {
			t.Skip("no downloaded lists")
		}
		rs, err := ParseRanges(f)
		_ = f.Close()
		if err != nil {
			t.Fatal(err)
		}
		kept = append(kept, rs)
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	total := 0
	for _, rs := range kept {
		total += rs.Len()
	}
	t.Logf("%d ranges hold %d KB", total, (after.HeapAlloc-before.HeapAlloc)/1024)
	runtime.KeepAlive(kept)
}

// The packed lookup must agree with a plain scan of the parsed spans, on
// addresses at, just inside and just outside every range, and at random.
func TestPackedMatchesScan(t *testing.T) {
	lines := "1.2.3.0/24\n1.2.4.0/24\n10.0.0.5\n255.255.255.0/24\n0.0.0.0/8\n2001:db8::/32\n2001:db9::1\nffff:ffff::/32\n9.9.9.9/32\n"
	rs, err := ParseRanges(strings.NewReader(lines))
	if err != nil {
		t.Fatal(err)
	}
	var spans []span
	for _, l := range strings.Fields(lines) {
		s, _ := spanOf(l)
		spans = append(spans, s)
	}
	scan := func(a netip.Addr) bool {
		for _, s := range spans {
			if s.lo.BitLen() == a.BitLen() && !a.Less(s.lo) && !s.hi.Less(a) {
				return true
			}
		}
		return false
	}
	var probes []netip.Addr
	for _, s := range spans {
		probes = append(probes, s.lo, s.hi, s.lo.Prev(), s.hi.Next())
	}
	rng := rand.New(rand.NewPCG(1, 2))
	for range 20000 {
		var b4 [4]byte
		binary.BigEndian.PutUint32(b4[:], rng.Uint32())
		var b16 [16]byte
		binary.BigEndian.PutUint64(b16[:8], 0x20010db800000000|rng.Uint64()>>40)
		binary.BigEndian.PutUint64(b16[8:], rng.Uint64())
		probes = append(probes, netip.AddrFrom4(b4), netip.AddrFrom16(b16))
	}
	for _, a := range probes {
		if !a.IsValid() {
			continue
		}
		if got, want := rs.Contains(a), scan(a); got != want {
			t.Fatalf("Contains(%s) = %v, scan says %v", a, got, want)
		}
	}
}
