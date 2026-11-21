package avatar

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

func TestFinishForEdges(t *testing.T) {
	tests := []struct {
		v    float64
		want finish
	}{
		{0, finishObsidian},
		{0.0099, finishObsidian},
		{0.01, finishPearl},
		{0.0499, finishPearl},
		{0.05, finishGilded},
		{0.1499, finishGilded},
		{0.15, finishNone},
		{0.9999, finishNone},
	}
	for _, tt := range tests {
		if got := finishFor(tt.v); got != tt.want {
			t.Errorf("finishFor(%v) = %d, want %d", tt.v, got, tt.want)
		}
	}
}

// Across many names each finish turns up about as often as finishOdds says,
// so the seed really spreads them and none is far rarer or commoner.
func TestFinishOddsOverNames(t *testing.T) {
	const names = 100_000
	counts := map[finish]int{}
	for i := range names {
		counts[For3(fmt.Sprintf("person%d", i), "female").Finish]++
	}
	for _, o := range finishOdds {
		got, want := float64(counts[o.finish])/names, float64(o.per10k)/10_000
		if math.Abs(got-want) > want*0.15 {
			t.Errorf("finish %d: %.4f of names, want about %.4f", o.finish, got, want)
		}
	}
}

// A face with no finish must be painted exactly as before finishes
// existed: same colours, no extra defs.
func TestPlainPaintIsThePrototype(t *testing.T) {
	for i := 0; ; i++ {
		f := For3(fmt.Sprintf("plain%d", i), "male")
		if f.Finish != finishNone {
			continue
		}
		l := f.layers()
		p := paintFor(finishNone, l, genderColours[f.Gender])
		if p.tones != l.ramp || p.inlay != l.inlayColour || p.trim != l.accent || p.defs != "" || p.overlay != "" || p.glow != "" {
			t.Fatalf("plain paint differs from the prototype: %+v", p)
		}
		if strings.Contains(string(FaceSVG(f)), "<defs>") {
			t.Fatal("a plain face carries defs")
		}
		return
	}
}

// Every finish keeps the gender colour somewhere on the face, so a rare
// face still says who the person said they are.
func TestFinishesKeepTheGenderColour(t *testing.T) {
	for _, fin := range []finish{finishGilded, finishPearl, finishObsidian} {
		for g, base := range genderColours {
			l := For3("anyone", g).layers()
			p := paintFor(fin, l, base)
			svg := strings.Join(append(p.tones[:], p.trim, p.glow), " ")
			if fin != finishObsidian && !strings.Contains(svg, base) {
				t.Errorf("finish %d, %s: gender colour %s not used", fin, g, base)
			}
			if fin == finishObsidian && p.trim != base {
				t.Errorf("obsidian, %s: edge %s, want the gender colour %s", g, p.trim, base)
			}
		}
	}
}
