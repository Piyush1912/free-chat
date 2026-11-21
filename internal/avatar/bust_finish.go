package avatar

// A small share of names get a rare finish painted over their mask. The
// animal, shape and accent never change, so a rare face is still clearly
// that person's face, and nothing outside the face says it is rare: people
// notice it on their own. The finish only repaints colours; the mask's
// geometry stays the prototype's (see TestFacesMatchPrototype).

type finish int

const (
	finishNone finish = iota
	finishGilded
	finishPearl
	finishObsidian
)

// finishOdds are how many names in 10,000 get each finish, rarest first,
// picked by the user from rendered drafts on 2026-11-20. Whole numbers
// keep the edges exact; summed float chances drift past them.
var finishOdds = []struct {
	finish finish
	per10k int
}{
	{finishObsidian, 100}, // 1 in 100
	{finishPearl, 400},    // 1 in 25
	{finishGilded, 1000},  // 1 in 10
}

// finishFor maps one of the face's draws (0 to 1) to its finish.
func finishFor(v float64) finish {
	slot := int(v * 10_000)
	edge := 0
	for _, o := range finishOdds {
		edge += o.per10k
		if slot < edge {
			return o.finish
		}
	}
	return finishNone
}

// paint is the colouring of a face's layers: the plain one is exactly the
// prototype's, a finish replaces parts of it.
type paint struct {
	defs      string    // gradients and filters the finish refers to
	tones     [6]string // the mask's facet shades, dark to light
	inlay     string
	trim      string
	trimWidth string
	overlay   string // drawn again over every shaded facet
	glow      string // a blurred trim behind the real one
}

const (
	goldDefs  = `<linearGradient id="gold" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#FFF1BF"/><stop offset=".45" stop-color="#E7B24E"/><stop offset=".7" stop-color="#B07A23"/><stop offset="1" stop-color="#FFD978"/></linearGradient>`
	pearlDefs = `<linearGradient id="pearl" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#FFFFFF" stop-opacity=".55"/><stop offset=".35" stop-color="#BFE8FF" stop-opacity=".25"/><stop offset=".65" stop-color="#FFC8E8" stop-opacity=".3"/><stop offset="1" stop-color="#FFFFFF" stop-opacity=".1"/></linearGradient>`
	glowDefs  = `<filter id="glow" x="-20%" y="-20%" width="140%" height="140%"><feGaussianBlur stdDeviation="2.2"/></filter>`
)

// paintFor colours l for finish fin on a mask whose body is base (the
// gender colour). Every finish keeps the gender readable: gold leaves the
// body alone, pearl lightens it, obsidian moves it to a glowing edge.
func paintFor(fin finish, l faceLayers, base string) paint {
	p := paint{tones: l.ramp, inlay: l.inlayColour, trim: l.accent, trimWidth: "1.2"}
	switch fin {
	case finishGilded:
		p.defs, p.inlay, p.trim, p.trimWidth = goldDefs, "url(#gold)", "url(#gold)", "1.7"
	case finishPearl:
		for i := range p.tones {
			p.tones[i] = l.ramp[min(len(l.ramp)-1, i+1)]
		}
		p.defs, p.overlay, p.inlay, p.trim, p.trimWidth = pearlDefs, "url(#pearl)", "#FBF6EC", "#F6EEDC", "1.4"
	case finishObsidian:
		for i := range p.tones {
			p.tones[i] = mix(l.ramp[i], sceneInk, 0.72)
		}
		p.defs, p.trim, p.trimWidth, p.glow = glowDefs, base, "1.5", base
	}
	return p
}
