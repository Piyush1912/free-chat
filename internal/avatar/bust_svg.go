package avatar

import (
	"strings"
)

// FaceSVG draws f. The scene is 200 x 200, framed to the bust; empty
// layers are left out to keep the file small.
func FaceSVG(f Face) []byte {
	l := f.layers()
	p := paintFor(f.Finish, l, genderColours[f.Gender])
	var b strings.Builder
	b.Grow(24 << 10)
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="22 22 156 156">`)
	if p.defs != "" {
		b.WriteString(`<defs>` + p.defs + `</defs>`)
	}
	b.WriteString(`<rect width="200" height="200" fill="` + sceneBg + `"/>`)
	b.WriteString(`<circle cx="100" cy="94" r="68" fill="` + sceneDisc + `"/>`)
	fill := func(d, colour string) {
		if d != "" {
			b.WriteString(`<path d="` + d + `" fill="` + colour + `"/>`)
		}
	}
	fill(l.hairBack, sceneHair)
	fill(l.shoulders, sceneSkin)
	fill(l.neck, sceneShadow)
	fill(l.ears, sceneSkin)
	fill(l.head, sceneSkin)
	fill(l.hairFront, sceneHair)
	if l.drop != "" {
		b.WriteString(`<path d="` + l.drop + `" fill="#000000" fill-opacity="0.45"/>`)
	}
	// A hairline stroke in each facet's own colour closes the seams that
	// anti-aliasing leaves between neighbouring facets.
	b.WriteString(`<g stroke-width="0.6" stroke-linejoin="round">`)
	facets := func(d, colour string) {
		if d != "" {
			b.WriteString(`<path d="` + d + `" fill="` + colour + `" stroke="` + colour + `"/>`)
		}
	}
	for i, d := range l.tones {
		facets(d, p.tones[i])
	}
	facets(l.inlay, p.inlay)
	facets(l.dark, l.darkColour)
	b.WriteString(`</g>`)
	if p.overlay != "" {
		for _, d := range l.tones {
			fill(d, p.overlay)
		}
	}
	if l.trim != "" {
		if p.glow != "" {
			b.WriteString(`<path d="` + l.trim + `" fill="none" stroke="` + p.glow + `" stroke-width="4" stroke-opacity="0.8" filter="url(#glow)"/>`)
		}
		b.WriteString(`<path d="` + l.trim + `" fill="none" stroke="` + p.trim + `" stroke-width="` + p.trimWidth + `" stroke-linejoin="round" stroke-linecap="round"/>`)
	}
	b.WriteString(`</svg>`)
	return []byte(b.String())
}
