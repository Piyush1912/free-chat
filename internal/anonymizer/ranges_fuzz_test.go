package anonymizer

import (
	"net/netip"
	"strings"
	"testing"
)

// FuzzParseRanges reads list files downloaded from third parties, so any
// bytes may arrive. Parsing must not panic, and every plain address line
// it accepts must then be found by Contains, or a listed VPN exit would
// get through.
func FuzzParseRanges(f *testing.F) {
	for _, seed := range []string{
		"1.2.3.4\n10.0.0.0/8\n", "# comment\n\n2001:db8::/32,US,CA,LA\n", "::ffff:1.2.3.4\n",
		"0.0.0.0/0\n", "::/0\n", "1.2.3.4/33\n", "999.1.1.1\n", "1.2.3.4 tor exit\n", "\xff\xfe\n",
		"10.0.0.0/8\n10.1.0.0/16\n10.255.255.255\n", strings.Repeat("a", 70000),
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, list string) {
		rs, err := ParseRanges(strings.NewReader(list))
		if err != nil {
			return // a line over the scanner's limit
		}
		for line := range strings.SplitSeq(list, "\n") {
			field := strings.TrimSpace(line)
			if i := strings.IndexAny(field, ", \t"); i >= 0 {
				field = field[:i]
			}
			a, err := netip.ParseAddr(field)
			if err != nil || a.Zone() != "" || field[0] == '#' {
				continue // a zoned address is never a client's
			}
			if !rs.Contains(a) {
				t.Fatalf("listed address %s is not contained", a)
			}
		}
	})
}
