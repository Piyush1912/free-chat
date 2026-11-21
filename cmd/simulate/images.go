package main

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"hash/crc32"
	"hash/fnv"
	"image"
	"image/color"
	"image/color/palette"
	"image/gif"
	"image/jpeg"
	"image/png"
	"net/http"

	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

// The corpus is built in memory so the repo carries a generator, not
// megabytes of pictures. Only formats Go cannot write live in testdata.

var (
	//go:embed testdata/progressive.jpg
	progressiveJPEG []byte
	//go:embed testdata/lossy.webp
	lossyWebP []byte
	//go:embed testdata/lossless-alpha.webp
	losslessWebP []byte
	//go:embed testdata/animated.webp
	animatedWebP []byte
	//go:embed testdata/photo.heic
	heicPhoto []byte
)

// defaultMaxUpload is the server's MEDIA_MAX_UPLOAD_SIZE default; the
// over-limit sample is one byte past it.
const defaultMaxUpload = 10 << 20

// sample is one file a person might pick, and the status the upload must
// get. A refused sample tests that the server says no, and says it clearly.
type sample struct {
	Name        string // also the file name sent
	ContentType string // what the browser would send for that file
	Data        []byte
	Want        int
}

func (s sample) accepted() bool { return s.Want == http.StatusCreated }

// newCorpus builds every sample. It takes a moment (a 12 MP JPEG is among
// them), so callers build it once and share it.
func newCorpus() []sample {
	normal := encodeJPEG(labelled(1280, 960, "1280x960"), 85)
	return []sample{
		{"jpeg-1x1.jpg", "image/jpeg", encodeJPEG(labelled(1, 1, ""), 90), http.StatusCreated},
		{"jpeg-16x16.jpg", "image/jpeg", encodeJPEG(labelled(16, 16, ""), 90), http.StatusCreated},
		{"jpeg-1280x960.jpg", "image/jpeg", normal, http.StatusCreated},
		{"jpeg-4000x3000.jpg", "image/jpeg", encodeJPEG(speckled(labelled(4000, 3000, "4000x3000")), 92), http.StatusCreated},
		{"jpeg-wide-6000x200.jpg", "image/jpeg", encodeJPEG(labelled(6000, 200, "very wide 6000x200"), 85), http.StatusCreated},
		{"jpeg-tall-200x6000.jpg", "image/jpeg", encodeJPEG(labelled(200, 6000, "tall"), 85), http.StatusCreated},
		{"jpeg-progressive.jpg", "image/jpeg", progressiveJPEG, http.StatusCreated},
		{"jpeg-exif-rotated-gps.jpg", "image/jpeg", rotatedPhoneJPEG(), http.StatusCreated},
		{"jpeg-gray.jpg", "image/jpeg", encodeJPEG(grayscale(labelled(640, 480, "grayscale")), 85), http.StatusCreated},
		{"png-alpha.png", "image/png", encodePNG(transparentBadge(400)), http.StatusCreated},
		{"png-16bit.png", "image/png", encodePNG(deepColour(labelled(640, 480, "16-bit PNG"))), http.StatusCreated},
		{"png-palette.png", "image/png", encodePNG(paletted(labelled(320, 240, "palette PNG"))), http.StatusCreated},
		{"gif-animated.gif", "image/gif", animatedGIF(200, 150, 6), http.StatusCreated},
		{"gif-still.gif", "image/gif", animatedGIF(200, 150, 1), http.StatusCreated},
		{"webp-lossy.webp", "image/webp", lossyWebP, http.StatusCreated},
		{"webp-lossless-alpha.webp", "image/webp", losslessWebP, http.StatusCreated},

		{"over-limit.jpg", "image/jpeg", padded(normal, defaultMaxUpload+1), http.StatusRequestEntityTooLarge},
		{"png-bomb-20000x20000.png", "image/png", withPNGSize(encodePNG(labelled(1, 1, "")), 20000, 20000), http.StatusRequestEntityTooLarge},
		{"jpeg-truncated.jpg", "image/jpeg", normal[:len(normal)/2], http.StatusUnsupportedMediaType},
		{"not-an-image.jpg", "image/jpeg", []byte("this is a text file with a .jpg name\n"), http.StatusUnsupportedMediaType},
		{"drawing.svg", "image/svg+xml", []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><rect width="10" height="10"/></svg>`), http.StatusUnsupportedMediaType},
		{"photo.heic", "image/heic", heicPhoto, http.StatusUnsupportedMediaType},
		{"webp-animated.webp", "image/webp", animatedWebP, http.StatusUnsupportedMediaType},
	}
}

// split parts a corpus into the files the server takes and the ones it
// must refuse, keeping order so bots cycle predictably.
func split(corpus []sample) (good, bad []sample) {
	for _, s := range corpus {
		if s.accepted() {
			good = append(good, s)
		} else {
			bad = append(bad, s)
		}
	}
	return good, bad
}

// profilePhotos are the samples members pick as their photo: the cases a
// photo is most likely to show wrong (turned, transparent, animated, WebP,
// huge, a strip).
var profilePhotos = []string{
	"jpeg-exif-rotated-gps.jpg", "png-alpha.png", "gif-animated.gif",
	"webp-lossy.webp", "jpeg-4000x3000.jpg", "jpeg-tall-200x6000.jpg",
}

// profilePhoto is the k-th member's photo, out of the good samples.
func profilePhoto(good []sample, k int) sample {
	name := profilePhotos[k%len(profilePhotos)]
	for _, s := range good {
		if s.Name == name {
			return s
		}
	}
	return good[k%len(good)]
}

// labelled is a gradient with text across it, so each sample is easy to
// tell apart in a screenshot even after the server shrinks it. The hue
// comes from the text, so different samples never share a file hash.
func labelled(w, h int, text string) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	base := hueOf(text)
	for y := range h {
		for x := range w {
			t := uint8(255 * (x + y) / max(1, w+h-2))
			img.SetRGBA(x, y, color.RGBA{base.R/2 + t/2, base.G / 2, base.B/2 + (255-t)/2, 255})
		}
	}
	if text != "" {
		drawBigText(img, text)
	}
	return img
}

func hueOf(text string) color.RGBA {
	h := fnv.New32a()
	_, _ = h.Write([]byte(text))
	v := h.Sum32()
	return color.RGBA{uint8(v), uint8(v >> 8), uint8(v >> 16), 255}
}

// drawBigText writes text with the one built-in bitmap font, scaled up to
// fill most of the width, because a 13 px label vanishes in a thumbnail.
func drawBigText(dst *image.RGBA, text string) {
	face := basicfont.Face7x13
	small := image.NewRGBA(image.Rect(0, 0, font.MeasureString(face, text).Ceil()+2, 15))
	d := font.Drawer{Dst: small, Src: image.White, Face: face, Dot: fixed.P(1, 12)}
	d.DrawString(text)
	b := dst.Bounds()
	scale := min(b.Dx()*9/10/small.Bounds().Dx(), b.Dy()*6/10/small.Bounds().Dy())
	if scale < 1 {
		return
	}
	w, h := small.Bounds().Dx()*scale, small.Bounds().Dy()*scale
	at := image.Rect((b.Dx()-w)/2, (b.Dy()-h)/2, (b.Dx()+w)/2, (b.Dy()+h)/2)
	draw.NearestNeighbor.Scale(dst, at, small, small.Bounds(), draw.Over, nil)
}

// speckled adds per-pixel noise, like sensor grain, so a 12 MP
// sample weighs megabytes as a real phone photo does instead of the few
// hundred KB a smooth gradient compresses to. A fixed LCG keeps it the
// same bytes on every run. It writes into img rather than a copy: callers
// pass a fresh image, and a copy of 12 MP is 48 MB.
func speckled(img *image.RGBA) *image.RGBA {
	seed := uint32(1)
	for i := range img.Pix {
		if i%4 == 3 {
			continue
		}
		seed = seed*1664525 + 1013904223
		img.Pix[i] = uint8(max(0, min(255, int(img.Pix[i])+int(seed>>27)-16)))
	}
	return img
}

func encodeJPEG(img image.Image, quality int) []byte {
	var buf bytes.Buffer
	_ = jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}) // writing to memory cannot fail
	return buf.Bytes()
}

func encodePNG(img image.Image) []byte {
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func grayscale(src image.Image) *image.Gray {
	dst := image.NewGray(src.Bounds())
	draw.Draw(dst, dst.Bounds(), src, image.Point{}, draw.Src)
	return dst
}

// deepColour copies src into 16 bits per channel, which png.Encode writes
// as a 16-bit PNG.
func deepColour(src image.Image) *image.NRGBA64 {
	dst := image.NewNRGBA64(src.Bounds())
	draw.Draw(dst, dst.Bounds(), src, image.Point{}, draw.Src)
	return dst
}

func paletted(src image.Image) *image.Paletted {
	dst := image.NewPaletted(src.Bounds(), palette.Plan9)
	draw.Draw(dst, dst.Bounds(), src, image.Point{}, draw.Src)
	return dst
}

// transparentBadge is an opaque disc on a fully transparent square: the
// server flattens PNGs to JPEG, so the corners show what it fills with.
func transparentBadge(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	disc := labelled(size, size, "alpha")
	r := size / 2
	for y := range size {
		for x := range size {
			if dx, dy := x-r, y-r; dx*dx+dy*dy < r*r {
				img.Set(x, y, disc.At(x, y))
			}
		}
	}
	return img
}

// animatedGIF is a square sliding across frames; one frame makes a still GIF.
func animatedGIF(w, h, frames int) []byte {
	pal := color.Palette{color.White, color.Black, color.RGBA{0xe7, 0x6f, 0x51, 255}, color.RGBA{0x2a, 0x9d, 0x8f, 255}}
	g := &gif.GIF{LoopCount: 0}
	side := h / 3
	for i := range frames {
		img := image.NewPaletted(image.Rect(0, 0, w, h), pal)
		draw.Draw(img, img.Bounds(), image.NewUniform(pal[3]), image.Point{}, draw.Src)
		x := (w - side) * i / max(1, frames-1)
		draw.Draw(img, image.Rect(x, side, x+side, 2*side), image.NewUniform(pal[2]), image.Point{}, draw.Src)
		g.Image = append(g.Image, img)
		g.Delay = append(g.Delay, 25)
	}
	var buf bytes.Buffer
	_ = gif.EncodeAll(&buf, g)
	return buf.Bytes()
}

// rotatedPhoneJPEG is what a phone held upright saves: the sensor's
// landscape pixels plus an EXIF tag saying "turn 90 degrees clockwise to
// show", and the GPS position of the shot. Shown right, it is a portrait
// with "upright" reading normally; the GPS must never leave the server.
func rotatedPhoneJPEG() []byte {
	portrait := labelled(600, 800, "upright")
	return withEXIF(encodeJPEG(turnedLeft(portrait), 85), 6, [3]uint32{51, 30, 26}, [3]uint32{0, 7, 39})
}

// turnedLeft rotates src 90 degrees anticlockwise, undoing EXIF orientation 6.
func turnedLeft(src *image.RGBA) *image.RGBA {
	b := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dy(), b.Dx()))
	for y := range b.Dx() {
		for x := range b.Dy() {
			dst.SetRGBA(x, y, src.RGBAAt(b.Dx()-1-y, x))
		}
	}
	return dst
}

// withEXIF inserts an EXIF block after the JPEG start marker: IFD0 holds
// the orientation and a pointer to a GPS IFD with latitude N and
// longitude E in degrees, minutes, seconds. Big-endian TIFF; offsets
// count from the TIFF header.
func withEXIF(jpg []byte, orientation uint16, lat, lon [3]uint32) []byte {
	const ifd0At, gpsAt, latAt, lonAt = 8, 38, 92, 116
	be := binary.BigEndian
	entry := func(b []byte, tag, typ uint16, count, value uint32) []byte {
		b = be.AppendUint16(b, tag)
		b = be.AppendUint16(b, typ)
		b = be.AppendUint32(b, count)
		return be.AppendUint32(b, value)
	}
	const short, long, ascii, rational = 3, 4, 2, 5
	tiff := append([]byte("MM\x00\x2a"), 0, 0, 0, ifd0At)
	tiff = be.AppendUint16(tiff, 2)
	tiff = entry(tiff, 0x0112, short, 1, uint32(orientation)<<16) // a SHORT sits in the high half
	tiff = entry(tiff, 0x8825, long, 1, gpsAt)
	tiff = be.AppendUint32(tiff, 0)
	tiff = be.AppendUint16(tiff, 4)
	tiff = entry(tiff, 0x0001, ascii, 2, 'N'<<24)
	tiff = entry(tiff, 0x0002, rational, 3, latAt)
	tiff = entry(tiff, 0x0003, ascii, 2, 'E'<<24)
	tiff = entry(tiff, 0x0004, rational, 3, lonAt)
	tiff = be.AppendUint32(tiff, 0)
	for _, dms := range [][3]uint32{lat, lon} {
		for _, v := range dms {
			tiff = be.AppendUint32(tiff, v)
			tiff = be.AppendUint32(tiff, 1)
		}
	}
	app1 := []byte{0xFF, 0xE1}
	app1 = be.AppendUint16(app1, uint16(2+6+len(tiff)))
	app1 = append(append(app1, "Exif\x00\x00"...), tiff...)
	out := make([]byte, 0, len(jpg)+len(app1))
	out = append(out, jpg[:2]...)
	out = append(out, app1...)
	return append(out, jpg[2:]...)
}

// padded grows a real JPEG to size with bytes after its end marker, so
// only its length is wrong.
func padded(jpg []byte, size int) []byte {
	out := make([]byte, size)
	copy(out, jpg)
	return out
}

// withPNGSize rewrites a PNG header to claim w x h: a small file that
// would need gigabytes to decode, which the server must refuse unread.
func withPNGSize(pngData []byte, w, h uint32) []byte {
	out := bytes.Clone(pngData)
	const ihdr = 8 + 4 // signature, then the chunk length
	binary.BigEndian.PutUint32(out[ihdr+4:], w)
	binary.BigEndian.PutUint32(out[ihdr+8:], h)
	binary.BigEndian.PutUint32(out[ihdr+4+13:], crc32.ChecksumIEEE(out[ihdr:ihdr+4+13]))
	return out
}
