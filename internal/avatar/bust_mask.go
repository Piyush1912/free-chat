package avatar

import (
	"math"
	"slices"
	"strconv"
	"strings"
)

type vec3 [3]float64

type facet [3]vec3

// maskMesh is one half of the mask as a grid of (u, v, depth) points: u
// runs from the centre line (0) out past the side of the head, v from the
// hairline (-1) toward the lip, both in units of the head's radii.
// Columns: centre line, nose side, eye, outer eye, wrap-around edge. Rows:
// hairline, forehead, brow, eye top, eye bottom, cheekbone, nostril, lip.
var maskMesh = [5][8]vec3{
	{{0, -0.95, 0.72}, {0, -0.65, 0.92}, {0, -0.35, 0.95}, {0, -0.12, 0.9}, {0, 0.05, 0.98}, {0, 0.25, 1.12}, {0, 0.45, 1.22}, {0, 0.62, 1.0}},
	{{0.3, -0.93, 0.66}, {0.28, -0.65, 0.88}, {0.24, -0.34, 0.9}, {0.2, -0.08, 0.74}, {0.21, -0.02, 0.74}, {0.15, 0.25, 0.88}, {0.17, 0.47, 0.95}, {0.2, 0.64, 0.82}},
	{{0.6, -0.86, 0.55}, {0.55, -0.6, 0.8}, {0.45, -0.33, 0.86}, {0.43, -0.2, 0.62}, {0.43, 0.1, 0.62}, {0.45, 0.27, 0.74}, {0.48, 0.47, 0.72}, {0.42, 0.66, 0.62}},
	{{0.86, -0.7, 0.36}, {0.88, -0.48, 0.45}, {0.8, -0.26, 0.55}, {0.68, -0.08, 0.55}, {0.69, -0.03, 0.55}, {0.8, 0.2, 0.56}, {0.78, 0.45, 0.48}, {0.66, 0.72, 0.38}},
	{{1.0, -0.58, 0.12}, {1.06, -0.4, 0.1}, {1.08, -0.2, 0.12}, {1.08, -0.05, 0.12}, {1.07, 0.06, 0.12}, {1.04, 0.25, 0.12}, {0.96, 0.5, 0.1}, {0.84, 0.7, 0.08}},
}

// maskOpening is the cells around the eye, left open. A cell is
// (column, row) of its top-left point.
var maskOpening = [][2]int{{1, 3}, {2, 3}}

// maskSpec is one animal. cover is the rows of cells the mask covers in
// each column, first to last. ears are extra facets above the head over
// named points: b1..b3 are the mask's top edge, x0 its outer corner, the
// rest are pts. inner is drawn dark inside the ear; stripes are cells
// whose first facet is dark; flare pulls the cheek edge out.
type maskSpec struct {
	Key      string
	cover    [4][2]int
	pts      map[string]vec3
	ears     [][3]string
	inner    []string
	stripes  [][2]int
	flare    [2]float64
	hasFlare bool
}

var maskSpecs = []maskSpec{
	{Key: "wolf", cover: [4][2]int{{0, 5}, {0, 5}, {0, 5}, {0, 4}},
		pts:   map[string]vec3{"t": {0.82, -1.5, 0.42}, "r": {0.6, -1.12, 0.6}},
		ears:  [][3]string{{"b1", "r", "b2"}, {"b1", "t", "r"}, {"r", "t", "b3"}, {"r", "b3", "b2"}},
		inner: []string{"b1", "t", "b3"}},
	{Key: "tiger", cover: [4][2]int{{0, 4}, {0, 5}, {0, 5}, {0, 5}},
		pts:     map[string]vec3{"t1": {0.48, -1.2, 0.55}, "t2": {0.74, -1.26, 0.48}, "t3": {0.9, -1.04, 0.38}},
		ears:    [][3]string{{"b1", "t1", "b2"}, {"b2", "t1", "t2"}, {"b2", "t2", "b3"}, {"b3", "t2", "t3"}},
		inner:   []string{"b2", "t2", "b3"},
		stripes: [][2]int{{1, 1}, {2, 0}, {3, 2}, {2, 2}, {3, 4}, {1, 5}, {0, 1}}},
	{Key: "fox", cover: [4][2]int{{0, 5}, {0, 5}, {0, 5}, {0, 5}},
		pts:   map[string]vec3{"t": {0.98, -1.48, 0.4}, "r": {0.66, -1.06, 0.58}},
		ears:  [][3]string{{"b1", "r", "b2"}, {"b1", "t", "r"}, {"r", "t", "b3"}, {"r", "b3", "b2"}},
		inner: []string{"b1", "t", "b3"}, flare: [2]float64{1.32, 0.36}, hasFlare: true},
	{Key: "cat", cover: [4][2]int{{0, 3}, {0, 4}, {0, 4}, {0, 4}},
		pts:   map[string]vec3{"t": {0.78, -1.3, 0.48}, "r": {0.6, -1.0, 0.6}},
		ears:  [][3]string{{"b2", "t", "r"}, {"r", "t", "b3"}, {"b2", "r", "b3"}},
		inner: []string{"b2", "t", "b3"}},
	{Key: "rabbit", cover: [4][2]int{{0, 3}, {0, 4}, {0, 4}, {0, 3}},
		pts:   map[string]vec3{"m1": {0.34, -1.3, 0.62}, "m2": {0.68, -1.32, 0.5}, "t": {0.56, -1.62, 0.52}},
		ears:  [][3]string{{"b1", "m1", "b2"}, {"m1", "m2", "b2"}, {"m1", "t", "m2"}},
		inner: []string{"b2", "m1", "t"}},
	{Key: "deer", cover: [4][2]int{{0, 4}, {0, 5}, {0, 5}, {0, 4}},
		pts: map[string]vec3{"t": {1.38, -0.98, 0.2}, "a0": {0.5, -0.9, 0.6}, "a1": {0.56, -1.62, 0.5}, "a2": {0.62, -1.6, 0.5},
			"a3": {0.6, -1.25, 0.55}, "a4": {0.92, -1.48, 0.45}, "a5": {0.94, -1.42, 0.45}},
		ears:  [][3]string{{"b3", "t", "x0"}, {"a0", "a1", "a2"}, {"a0", "a2", "b2"}, {"a3", "a4", "a5"}},
		inner: []string{"b3", "t", "x0"}},
	{Key: "bear", cover: [4][2]int{{0, 4}, {0, 4}, {0, 5}, {0, 4}},
		pts:   map[string]vec3{"t1": {0.5, -1.08, 0.55}, "t2": {0.7, -1.16, 0.5}, "t3": {0.86, -0.98, 0.4}},
		ears:  [][3]string{{"b1", "t1", "b2"}, {"b2", "t1", "t2"}, {"b2", "t2", "b3"}, {"b3", "t2", "t3"}},
		inner: []string{"b2", "t2", "t3"}},
	{Key: "owl", cover: [4][2]int{{1, 4}, {0, 5}, {0, 5}, {0, 4}},
		pts:     map[string]vec3{"t": {0.98, -1.28, 0.4}, "r": {0.78, -0.98, 0.5}},
		ears:    [][3]string{{"b2", "r", "t"}, {"r", "b3", "t"}},
		stripes: [][2]int{{1, 2}, {2, 2}}},
}

// halfMask is one side of the mask: dir -1 is the viewer's left, 1 the
// right. Both sides list facets in the same order, so facet i on one side
// mirrors facet i on the other.
type halfMask struct{ face, ears, dark []facet }

func buildHalfMask(spec maskSpec, mesh [5][8]vec3, g bustGeometry, dir float64) halfMask {
	toScreen := func(q vec3) vec3 {
		return vec3{sceneCX + float64(dir*q[0]*g.rx), sceneCY + float64(q[1]*g.ry), q[2] * g.rx * 0.9}
	}
	pt := func(k, j int) vec3 { return toScreen(mesh[k][j]) }
	named := map[string]vec3{"b1": pt(1, 0), "b2": pt(2, 0), "b3": pt(3, 0), "x0": pt(4, 0)}
	for n, q := range spec.pts {
		named[n] = toScreen(q)
	}
	var h halfMask
	for k, rows := range spec.cover {
		for j := rows[0]; j <= rows[1]; j++ {
			if slices.Contains(maskOpening, [2]int{k, j}) {
				continue
			}
			a, b, c, e := pt(k, j), pt(k+1, j), pt(k+1, j+1), pt(k, j+1)
			// Alternate the diagonal so the facets don't all lean one way.
			pair := [2]facet{{a, b, e}, {b, c, e}}
			if (k+j)%2 == 1 {
				pair = [2]facet{{a, b, c}, {a, c, e}}
			}
			if slices.Contains(spec.stripes, [2]int{k, j}) {
				h.dark = append(h.dark, pair[0])
				h.face = append(h.face, pair[1])
			} else {
				h.face = append(h.face, pair[0], pair[1])
			}
		}
	}
	for _, names := range spec.ears {
		h.ears = append(h.ears, facet{named[names[0]], named[names[1]], named[names[2]]})
	}
	if spec.inner != nil {
		p, q, r := named[spec.inner[0]], named[spec.inner[1]], named[spec.inner[2]]
		c0 := vec3{(p[0] + q[0] + r[0]) / 3, (p[1]+q[1]+r[1])/3 + 2, 0}
		shrink := func(v vec3) vec3 {
			return vec3{c0[0] + float64((v[0]-c0[0])*0.5), c0[1] + float64((v[1]-c0[1])*0.5), 0}
		}
		h.dark = append(h.dark, facet{shrink(p), shrink(q), shrink(r)})
	}
	return h
}

// hypot3 is V8's Math.hypot for three numbers (scaled, compensated sum).
// Shading must match the prototype to the last bit, or a facet near a
// tone boundary would flip.
func hypot3(v vec3) float64 {
	m := max(math.Abs(v[0]), math.Abs(v[1]), math.Abs(v[2]))
	if m == 0 {
		return 0
	}
	sum, comp := 0.0, 0.0
	for _, x := range v {
		n := math.Abs(x) / m
		summand := float64(n*n) - comp
		pre := sum + summand
		comp = (pre - sum) - summand
		sum = pre
	}
	return math.Sqrt(sum) * m
}

// maskLight comes from the upper left, in front.
var maskLight = func() vec3 {
	v := vec3{-0.45, -0.6, 0.66}
	n := hypot3(v)
	return vec3{v[0] / n, v[1] / n, v[2] / n}
}()

// facetBrightness is flat shading: how squarely a facet faces the light.
func facetBrightness(t facet) float64 {
	a, b, c := t[0], t[1], t[2]
	u := vec3{b[0] - a[0], b[1] - a[1], b[2] - a[2]}
	w := vec3{c[0] - a[0], c[1] - a[1], c[2] - a[2]}
	n := vec3{
		float64(u[1]*w[2]) - float64(u[2]*w[1]),
		float64(u[2]*w[0]) - float64(u[0]*w[2]),
		float64(u[0]*w[1]) - float64(u[1]*w[0]),
	}
	l := hypot3(n)
	if l == 0 {
		l = 1
	}
	n = vec3{n[0] / l, n[1] / l, n[2] / l}
	if n[2] < 0 {
		n = vec3{-n[0], -n[1], -n[2]}
	}
	return max(0, float64(n[0]*maskLight[0])+float64(n[1]*maskLight[1])+float64(n[2]*maskLight[2]))
}

// toneOf picks one of six tones, shadow to highlight.
func toneOf(bright float64) int {
	return min(5, max(0, jsRound((bright-0.3)/0.65*5)))
}

// Colours of the scene around the mask: everything near black, hair a
// shade lighter so only the outline changes between people.
const (
	sceneBg     = "#15161B"
	sceneDisc   = "#1D1E25"
	sceneSkin   = "#0A0B0E"
	sceneShadow = "#050608"
	sceneHair   = "#111217"
	sceneInk    = "#0E0F13" // the app's page colour, mixed into dark tones
)

// maskAccents is Drift's warm palette. The accent marks the mask as this
// person's own: trim, inner ear, stripes and two inlaid facets.
var maskAccents = []string{"#E8604C", "#C76B7E", "#F4A988", "#9C7BD8", "#6FBFAE", "#FFB547", "#E3B95A", "#C3CCD8", "#6FBF9A"}

func rgbOf(hex string) [3]float64 {
	v, _ := strconv.ParseUint(hex[1:], 16, 32)
	return [3]float64{float64(v >> 16 & 0xFF), float64(v >> 8 & 0xFF), float64(v & 0xFF)}
}

// mix blends hex colour a toward b by t, as lowercase #rrggbb.
func mix(a, b string, t float64) string {
	x, y := rgbOf(a), rgbOf(b)
	var sb strings.Builder
	sb.Grow(7)
	sb.WriteByte('#')
	for i := range 3 {
		v := jsRound(x[i] + float64((y[i]-x[i])*t))
		sb.WriteString(strconv.FormatInt(int64(v>>4), 16))
		sb.WriteString(strconv.FormatInt(int64(v&15), 16))
	}
	return sb.String()
}

// hue is in degrees, or -1 for a grey.
func hue(hex string) float64 {
	c := rgbOf(hex)
	r, g, b := c[0]/255, c[1]/255, c[2]/255
	mx, mn := max(r, g, b), min(r, g, b)
	d := mx - mn
	if d == 0 {
		return -1
	}
	var h float64
	switch mx {
	case r:
		h = math.Mod((g-b)/d, 6)
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return math.Mod(float64(h*60)+360, 360)
}

// accentFor picks the name's accent among those at least 50 degrees of
// hue from the gender colour, so the gender colour stays the mask's body.
func accentFor(base string, v float64) string {
	bh := hue(base)
	far := make([]string, 0, len(maskAccents))
	for _, a := range maskAccents {
		ah := hue(a)
		gap := math.Abs(ah - bh)
		if bh < 0 || ah < 0 || min(gap, 360-gap) >= 50 {
			far = append(far, a)
		}
	}
	return far[int(math.Floor(v*float64(len(far))))]
}

// faceLayers is everything drawn, back to front, as path data and colours.
type faceLayers struct {
	hairBack, shoulders, neck, ears, head, hairFront string
	drop                                             string
	tones                                            [6]string
	inlay, dark, trim                                string
	ramp                                             [6]string
	inlayColour, darkColour, accent                  string
}

func writeFacet(p *pathData, t facet, dx, dy float64) {
	p.cmd("M", t[0][0]+dx, t[0][1]+dy)
	p.cmd("L", t[1][0]+dx, t[1][1]+dy)
	p.cmd("L", t[2][0]+dx, t[2][1]+dy)
	p.cmd("Z")
}

// layers draws face f: the bust, then the mask built from both halves,
// shaded per facet, with a trim along every edge that belongs to only one
// facet (the outline and the rim of the eye opening).
func (f Face) layers() faceLayers {
	g := f.geometry()
	var l faceLayers
	l.head, l.ears, l.neck, l.shoulders = bustPaths(g)
	l.hairBack, l.hairFront = hairPaths(f.Body.hair, g)

	spec, mesh := f.Animal, maskMesh
	if spec.hasFlare {
		mesh[4][5][0], mesh[4][5][1] = spec.flare[0], spec.flare[1]
		mesh[4][6][0] = spec.flare[0] - 0.2
	}
	halves := [2]halfMask{buildHalfMask(spec, mesh, g, -1), buildHalfMask(spec, mesh, g, 1)}

	base := genderColours[f.Gender]
	l.accent = accentFor(base, f.draws[7])
	l.ramp = [6]string{mix(base, sceneInk, 0.62), mix(base, sceneInk, 0.44), mix(base, sceneInk, 0.24), base, mix(base, "#FFFFFF", 0.28), mix(base, "#FFFFFF", 0.55)}
	l.darkColour = mix(l.accent, sceneInk, 0.45)
	l.inlayColour = mix(l.accent, base, 0.25)

	// Two inlaid facets, the same pair on both sides.
	faces := len(halves[0].face)
	inlaid := []int{int(math.Floor(f.draws[8] * float64(faces))), int(math.Floor(f.draws[9] * float64(faces)))}

	var tones [6]pathData
	var inlay, drop, dark, trim pathData
	// Edges are keyed by their ends in tenths, as drawn; only the outline's
	// few edges are ever formatted.
	type tenths struct{ x, y int32 }
	type edge struct{ p, q tenths }
	var edges []edge
	counts := make(map[edge]int, 512)
	point := func(v vec3) tenths {
		return tenths{int32(math.Round(round1(v[0]) * 10)), int32(math.Round(round1(v[1]) * 10))}
	}
	addFacet := func(t facet, isInlay bool) {
		if isInlay {
			writeFacet(&inlay, t, 0, 0)
		} else {
			writeFacet(&tones[toneOf(facetBrightness(t))], t, 0, 0)
		}
		writeFacet(&drop, t, 0, 2.5)
		for i := range 3 {
			e := edge{point(t[i]), point(t[(i+1)%3])}
			if e.p.x > e.q.x || e.p.x == e.q.x && e.p.y > e.q.y {
				e.p, e.q = e.q, e.p
			}
			if counts[e] == 0 {
				edges = append(edges, e)
			}
			counts[e]++
		}
	}
	for _, h := range halves {
		for i, t := range h.face {
			addFacet(t, slices.Contains(inlaid, i))
		}
		for _, t := range h.ears {
			addFacet(t, false)
		}
	}
	for _, h := range halves {
		for _, t := range h.dark {
			writeFacet(&drop, t, 0, 2.5)
			writeFacet(&dark, t, 0, 0)
		}
	}
	// The prototype orders an edge's ends as "x,y" text, so the outline is
	// written in that order to match it.
	text := func(p tenths) string {
		return strconv.FormatFloat(float64(p.x)/10, 'f', -1, 64) + "," + strconv.FormatFloat(float64(p.y)/10, 'f', -1, 64)
	}
	for _, e := range edges {
		if counts[e] != 1 {
			continue
		}
		p, q := text(e.p), text(e.q)
		if p > q {
			p, q = q, p
		}
		trim.word("M " + strings.Replace(p, ",", " ", 1) + " L " + strings.Replace(q, ",", " ", 1))
	}
	for i := range tones {
		l.tones[i] = tones[i].String()
	}
	l.inlay, l.drop, l.dark, l.trim = inlay.String(), drop.String(), dark.String(), trim.String()
	return l
}
