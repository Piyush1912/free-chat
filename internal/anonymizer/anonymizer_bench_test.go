package anonymizer

import (
	"fmt"
	"strings"
	"testing"
)

// IsAnonymous runs on every resumed request (HTTP and socket), against
// about 50,000 ranges in production.
func BenchmarkIsAnonymous(b *testing.B) {
	var sb strings.Builder
	for i := range 50000 {
		fmt.Fprintf(&sb, "%d.%d.%d.0/24\n", 11+i/65536%200, i/256%256, i%256)
	}
	r, err := ParseRanges(strings.NewReader(sb.String()))
	if err != nil {
		b.Fatal(err)
	}
	g := NewGuard("", nil)
	g.cur.Store(&lists{blocked: []Ranges{r, r, r}, exempt: []Ranges{r}})
	b.ReportAllocs()
	for b.Loop() {
		g.IsAnonymous("73.162.10.10")
	}
}
