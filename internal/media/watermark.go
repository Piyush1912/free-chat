package media

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"strconv"
	"sync"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// Screenshots cannot be blocked in a browser, so every copy names its
// viewer instead: a leaked screenshot points back at the account that took
// it. The mark is faint enough to look past and spread over the whole image
// so it cannot be cropped out.
var (
	markInk    = image.NewUniform(color.NRGBA{255, 255, 255, 34})
	markShadow = image.NewUniform(color.NRGBA{0, 0, 0, 26})
)

const markQuality = 85

// viewerLabel is the text burned into one viewer's copy. The account id is
// what traces a leak; the name alone is not unique once a guest leaves.
func viewerLabel(name string, viewer uint64, at time.Time) string {
	return name + " · #" + strconv.FormatUint(viewer, 10) + " · " + at.UTC().Format("2 Jan 15:04")
}

// markForViewer returns src (a JPEG) with label tiled across it.
func markForViewer(src []byte, label string) ([]byte, error) {
	img, err := jpeg.Decode(bytes.NewReader(src))
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	canvas := image.NewRGBA(b)
	draw.Draw(canvas, b, img, b.Min, draw.Src)

	face, err := markFace(markSize(b.Dx()))
	if err != nil {
		return nil, err
	}
	mask := labelMask(face, label)
	tileMask(canvas, mask)

	var buf bytes.Buffer
	buf.Grow(len(src) + len(src)/8)
	if err := jpeg.Encode(&buf, canvas, &jpeg.Options{Quality: markQuality}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// markSize keeps the text readable on a thumbnail and unobtrusive on a
// full-size photo: about 40 characters per image width.
func markSize(width int) float64 { return max(9, float64(width)/48) }

// tileMask stamps mask in staggered rows so every region of the image,
// down to a quarter crop, carries at least one whole label.
func tileMask(dst *image.RGBA, mask *image.Alpha) {
	b, m := dst.Bounds(), mask.Bounds()
	stepX, stepY := m.Dx()+m.Dy()*3, m.Dy()*4
	for row, y := 0, b.Min.Y-m.Dy()/2; y < b.Max.Y; row, y = row+1, y+stepY {
		x := b.Min.X - (row%2)*stepX/2
		for ; x < b.Max.X; x += stepX {
			at := image.Pt(x, y)
			draw.DrawMask(dst, m.Add(at).Add(image.Pt(1, 1)), markShadow, image.Point{}, mask, m.Min, draw.Over)
			draw.DrawMask(dst, m.Add(at), markInk, image.Point{}, mask, m.Min, draw.Over)
		}
	}
}

// labelMask renders label once; tiling reuses it instead of laying out
// the glyphs again for every repeat.
func labelMask(face font.Face, label string) *image.Alpha {
	metrics := face.Metrics()
	width := font.MeasureString(face, label).Ceil()
	height := (metrics.Ascent + metrics.Descent).Ceil()
	mask := image.NewAlpha(image.Rect(0, 0, width, height))
	d := font.Drawer{Dst: mask, Src: image.Opaque, Face: face, Dot: fixed.Point26_6{Y: metrics.Ascent}}
	d.DrawString(label)
	return mask
}

// markFont is parsed once. Faces are made per call because an opentype
// face keeps scratch buffers and is not safe for concurrent use.
var markFont = sync.OnceValues(func() (*opentype.Font, error) { return opentype.Parse(goregular.TTF) })

func markFace(size float64) (font.Face, error) {
	f, err := markFont()
	if err != nil {
		return nil, err
	}
	return opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
}
