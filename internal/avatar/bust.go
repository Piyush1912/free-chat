package avatar

import (
	"math"
	"net/url"
	"strconv"
)

// V3: masked faces. A near-black bust wears a low-poly animal mask over
// both eyes. The mask is shaded in tones of the person's gender colour and
// trimmed in an accent picked by the name, so faces of one gender still
// differ. The prototype is the Faces v3 design canvas; testdata/golden_v3.json
// holds what it draws.

const VersionV3 = "v3"

// Gender colours are the app's name colours (--g-* in style.css), so a face
// and its name always agree. GenderUnset is for people who hide their
// gender: a neutral grey that claims nothing.
const GenderUnset = "unset"

var genderColours = map[string]string{
	"female":     "#FF8FC7",
	"male":       "#7FB2FF",
	"non-binary": "#C3A6FF",
	"femboy":     "#F2A0F0",
	"couple":     "#7FDDBE",
	"other":      "#D8D1C4",
	GenderUnset:  "#A3A1A8",
}

// GenderKey is the gender as it appears in a v3 URL; anything unknown,
// including a hidden gender, is GenderUnset.
func GenderKey(gender string) string {
	if _, ok := genderColours[gender]; ok {
		return gender
	}
	return GenderUnset
}

// URLV3 is where the v3 face for name and gender is served. The gender is
// in the path because it colours the mask, so a person who reveals it gets
// a new image instead of a stale cached one.
func URLV3(name, gender string) string {
	return "/avatar/" + VersionV3 + "/" + GenderKey(gender) + "/" + url.PathEscape(Normalize(name))
}

// Face is every decision behind a v3 face; For3 is pure.
type Face struct {
	Name, Gender string
	Animal       maskSpec
	Body         bustShape
	Finish       finish
	draws        [faceDraws]float64
}

// faceDraws: 0 animal, 1 rare finish, 2 body, 3-5 head and shoulder size,
// 7 accent, 8-9 inlaid facets. 6 is unused but kept so the order matches
// the prototype. The finish took draw 1, which the prototype drew but never
// used, so no other choice moved.
const faceDraws = 10

// For3 picks the face for name. The seed is FNV-1a over code points, then
// mulberry32, as in the prototype.
func For3(name, gender string) Face {
	key := Normalize(name)
	if key == "" {
		key = "stranger"
	}
	h := uint32(2166136261)
	for _, r := range key {
		h = (h ^ uint32(r)) * 16777619
	}
	next := mulberry32(h)
	f := Face{Name: key, Gender: GenderKey(gender)}
	for i := range f.draws {
		f.draws[i] = next()
	}
	f.Animal = pick(f.draws[0], maskSpecs)
	f.Body = pick(f.draws[2], bustShapes)
	f.Finish = finishFor(f.draws[1])
	return f
}

// bustShape is one silhouette: head radii, how square the jaw is, neck and
// shoulder width, and the hair drawn around it.
type bustShape struct {
	Key                   string
	rx, ry, jaw, neck, sh float64
	hair                  string
}

var bustShapes = []bustShape{
	{"crop", 33, 41, 0.62, 26, 78, "crop"},
	{"long", 31, 40, 0.55, 21, 68, "long"},
	{"bun", 31, 41, 0.56, 22, 70, "bun"},
	{"curls", 33, 40, 0.62, 25, 76, "curls"},
	{"hood", 32, 40, 0.6, 25, 80, "hood"},
	{"bob", 32, 39, 0.58, 23, 72, "bob"},
	{"buzz", 34, 42, 0.7, 30, 84, "none"},
}

// Centre of the head and the shoulder line, in the 200 x 200 scene.
const (
	sceneCX = 100.0
	sceneCY = 92.0
	sceneSh = 152.0
)

// bustGeometry is the head and shoulders after the per-name size jitter.
type bustGeometry struct {
	rx, ry, sh, jaw, neck float64
}

// geometry applies the name's small changes in head and shoulder size,
// so no two people of one body type are cut the same.
func (f Face) geometry() bustGeometry {
	b := f.Body
	return bustGeometry{
		rx:   b.rx * (0.95 + float64(0.1*f.draws[3])),
		ry:   b.ry * (0.96 + float64(0.08*f.draws[4])),
		sh:   b.sh * (0.92 + float64(0.16*f.draws[5])),
		jaw:  b.jaw,
		neck: b.neck * 0.82,
	}
}

// pathData writes SVG path data with every number rounded to 0.1, the
// precision the prototype draws at.
//
// Products are wrapped in float64() wherever they are added to something
// in this file: Go may otherwise fuse a*b+c into one FMA, which rounds
// differently from JavaScript and would move points off the prototype's.
//
// Numbers are appended straight into the buffer: formatting each one as
// its own string was most of a face's 2,900 allocations.
type pathData struct{ b []byte }

func (p *pathData) space() {
	if len(p.b) > 0 {
		p.b = append(p.b, ' ')
	}
}

func (p *pathData) word(s string) {
	p.space()
	p.b = append(p.b, s...)
}

func (p *pathData) num(x float64) {
	p.space()
	p.b = strconv.AppendFloat(p.b, round1(x), 'f', -1, 64)
}

func (p *pathData) cmd(c string, xs ...float64) {
	p.word(c)
	for _, x := range xs {
		p.num(x)
	}
}

func (p *pathData) String() string { return string(p.b) }

// round1 is the prototype's Math.round(n * 10) / 10.
func round1(x float64) float64 { return math.Floor(float64(x*10)+0.5) / 10 }

// bustPaths draws the silhouette: a front-facing bust with a skull widest
// above the ears, cheekbones, a jaw angle and chin, ears with a real
// outline, and the neck flowing into sloped shoulders, cropped like a
// portrait. Under the jaw the neck falls into shadow to give the chin depth.
func bustPaths(g bustGeometry) (head, ears, neck, shoulders string) {
	cx, cy, rx, ry := sceneCX, sceneCY, g.rx, g.ry
	top := cy - ry
	y := func(k float64) float64 { return cy + float64(ry*k) }
	jawU := 0.45 + float64(g.jaw*0.5)
	side := func(sx float64) func(float64) float64 {
		return func(u float64) float64 { return cx + float64(sx*u) }
	}

	// Each side is four curves from the crown to the chin; the left side
	// runs the same curves backwards.
	type knot struct{ c1x, c1y, c2x, c2y, x, y float64 }
	headCurves := []knot{
		{rx * 0.55, top, rx, y(-0.62), rx, y(-0.18)},
		{rx, y(0.05), rx * 0.95, y(0.22), rx * 0.93, y(0.36)},
		{rx * 0.9, y(0.55), rx * (jawU + 0.1), y(0.66), rx * jawU, y(0.76)},
		{rx * (jawU - 0.14), y(0.9), rx * 0.36, y(1), 0, y(1.04)},
	}
	var hp pathData
	hp.cmd("M", cx, top)
	right := side(1)
	for _, k := range headCurves {
		hp.cmd("C", right(k.c1x), k.c1y, right(k.c2x), k.c2y, right(k.x), k.y)
	}
	left := side(-1)
	for i := len(headCurves) - 1; i >= 0; i-- {
		k := headCurves[i]
		end := [2]float64{cx, top}
		if i > 0 {
			end = [2]float64{left(headCurves[i-1].x), headCurves[i-1].y}
		}
		hp.cmd("C", left(k.c2x), k.c2y, left(k.c1x), k.c1y, end[0], end[1])
	}
	hp.cmd("Z")

	var ep pathData
	for _, sx := range []float64{1, -1} {
		X := side(sx)
		ep.cmd("M", X(rx*0.96), y(-0.02))
		ep.cmd("C", X(rx+6), y(-0.06), X(rx+7.5), y(0.28), X(rx*0.94), y(0.42))
		ep.cmd("Z")
	}

	nh := float64(g.neck*0.62) + 2
	sw := g.sh * 0.88
	base := cy + ry + 12
	bodyCurves := []knot{
		{nh, y(0.95), nh + 1, base - 14, nh + 4, base - 8},
		{nh + 14, base - 2, sw * 0.55, base, sw * 0.78, base + 6},
		{sw * 0.95, base + 10, sw, base + 24, sw + 1, 210},
	}
	var sp pathData
	sp.cmd("M", cx+nh, y(0.55))
	for _, k := range bodyCurves {
		sp.cmd("C", right(k.c1x), k.c1y, right(k.c2x), k.c2y, right(k.x), k.y)
	}
	sp.cmd("L", cx-sw-1, 210)
	for i := len(bodyCurves) - 1; i >= 0; i-- {
		k := bodyCurves[i]
		end := [2]float64{left(nh), y(0.55)}
		if i > 0 {
			end = [2]float64{left(bodyCurves[i-1].x), bodyCurves[i-1].y}
		}
		sp.cmd("C", left(k.c2x), k.c2y, left(k.c1x), k.c1y, end[0], end[1])
	}
	sp.cmd("Z")

	var np pathData
	np.cmd("M", cx-nh, y(0.72))
	np.cmd("Q", cx, y(1.32), cx+nh, y(0.72))
	np.cmd("Z")
	return hp.String(), ep.String(), np.String(), sp.String()
}

// hairPaths draws the hair behind and in front of the head for one style.
func hairPaths(style string, g bustGeometry) (back, front string) {
	cx, cy, rx, ry := sceneCX, sceneCY, g.rx, g.ry
	top := cy - ry
	y := func(k float64) float64 { return cy + float64(ry*k) }
	oval := func(p *pathData, x, oy, r1, r2 float64) {
		p.cmd("M", x-r1, oy)
		p.cmd("a", r1, r2, 0, 1, 0, 2*r1, 0)
		p.cmd("a", r1, r2, 0, 1, 0, -2*r1, 0)
		p.cmd("Z")
	}
	cap := func(p *pathData, depth float64) {
		p.cmd("M", cx-rx-2, y(-0.15))
		p.cmd("C", cx-rx-3, top-10, cx+rx+3, top-10, cx+rx+2, y(-0.15))
		p.cmd("C", cx+float64(rx*0.7), y(-depth), cx-float64(rx*0.7), y(-depth), cx-rx-2, y(-0.15))
		p.cmd("Z")
	}
	crown := func(p *pathData) {
		p.cmd("M", cx-rx-5, y(-0.2))
		p.cmd("C", cx-rx-8, top-12, cx+rx+8, top-12, cx+rx+5, y(-0.2))
	}
	var b, fr pathData
	switch style {
	case "crop":
		cap(&fr, 0.52)
	case "long":
		crown(&b)
		b.cmd("C", cx+rx+12, y(0.6), cx+rx+14, sceneSh, cx+rx+18, sceneSh+16)
		b.cmd("L", cx-rx-18, sceneSh+16)
		b.cmd("C", cx-rx-14, sceneSh, cx-rx-12, y(0.6), cx-rx-5, y(-0.2))
		b.cmd("Z")
		cap(&fr, 0.5)
	case "bun":
		oval(&b, cx, top-7, 13, 12)
		cap(&fr, 0.52)
	case "curls":
		cap(&fr, 0.42)
		for k := range 9 {
			ang := math.Pi * (1 + float64(k)/8)
			r := 10 + float64(k%2)*2
			oval(&fr, cx+float64((rx+2)*math.Cos(ang)), cy-8+float64((ry+3)*math.Sin(ang)), r, r)
		}
	case "hood":
		b.cmd("M", cx-float64(g.sh*0.85), sceneSh+24)
		b.cmd("C", cx-rx-28, sceneSh-8, cx-rx-24, top-14, cx, top-17)
		b.cmd("C", cx+rx+24, top-14, cx+rx+28, sceneSh-8, cx+float64(g.sh*0.85), sceneSh+24)
		b.cmd("Z")
	case "bob":
		crown(&b)
		b.cmd("C", cx+rx+9, y(0.5), cx+rx+8, y(0.85), cx+rx-2, y(0.9))
		b.cmd("L", cx-rx+2, y(0.9))
		b.cmd("C", cx-rx-8, y(0.85), cx-rx-9, y(0.5), cx-rx-5, y(-0.2))
		b.cmd("Z")
		cap(&fr, 0.42)
	}
	return b.String(), fr.String()
}
