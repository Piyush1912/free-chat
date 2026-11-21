package media

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func readTestdata(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func encodePNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for x := range w {
		img.Set(x, 0, color.NRGBA{R: 200, A: 255})
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func dims(t *testing.T, data []byte) (int, int) {
	t.Helper()
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || format != "jpeg" {
		t.Fatalf("variant is not a JPEG: %v %s", err, format)
	}
	return cfg.Width, cfg.Height
}

func TestProcessVariants(t *testing.T) {
	p, err := Process(encodePNG(t, 2000, 1000))
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []struct {
		name string
		data []byte
		w, h int
	}{{"full", p.Full, 1280, 640}, {"thumb", p.Thumb, 320, 160}} {
		if w, h := dims(t, v.data); w != v.w || h != v.h {
			t.Errorf("%s = %dx%d, want %dx%d", v.name, w, h, v.w, v.h)
		}
	}
	if p.Width != 1280 || p.Height != 640 {
		t.Errorf("reported size %dx%d", p.Width, p.Height)
	}

	small, err := Process(encodePNG(t, 100, 50))
	if err != nil {
		t.Fatal(err)
	}
	if w, h := dims(t, small.Full); w != 100 || h != 50 {
		t.Errorf("small images must not be upscaled: %dx%d", w, h)
	}
}

func TestProcessStripsMetadata(t *testing.T) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 64, 64)), nil); err != nil {
		t.Fatal(err)
	}
	// Splice an EXIF APP1 segment with a fake GPS tag right after SOI.
	payload := []byte("Exif\x00\x00GPSLatitude=19.07N")
	app1 := append([]byte{0xFF, 0xE1, 0x00, byte(len(payload) + 2)}, payload...)
	raw := append(append([]byte{}, buf.Bytes()[:2]...), append(app1, buf.Bytes()[2:]...)...)

	p, err := Process(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range [][]byte{p.Full, p.Thumb} {
		if bytes.Contains(v, []byte("GPSLatitude")) || bytes.Contains(v, []byte("Exif")) {
			t.Fatal("re-encoded image still carries EXIF data")
		}
	}
}

func TestProcessRejects(t *testing.T) {
	tests := []struct {
		name string
		raw  []byte
		want error
	}{
		{"html disguised as image", []byte("<!DOCTYPE html><script>alert(1)</script>"), ErrInvalidType},
		{"empty", nil, ErrInvalidType},
		// Tiny file, huge declared canvas: rejected from the header alone.
		{"decompression bomb", encodePNG(t, 13_000, 1), ErrTooLarge},
		// Each gets its own message: the general one lists WebP as allowed.
		{"iPhone HEIC photo", readTestdata(t, "photo.heic"), ErrHEIC},
		{"moving WebP", readTestdata(t, "animated.webp"), ErrAnimatedWebP},
	}
	for _, tt := range tests {
		if _, err := Process(tt.raw); !errors.Is(err, tt.want) {
			t.Errorf("%s: got %v, want %v", tt.name, err, tt.want)
		}
	}
}

func TestRejectsDeepPixelBombs(t *testing.T) {
	// A 16-bit PNG that is tiny on disk but would decode to ~320 MB.
	var buf bytes.Buffer
	img := image.NewNRGBA64(image.Rect(0, 0, 6324, 6324))
	if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if _, err := Process(buf.Bytes()); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("got %v, want ErrTooLarge (%d bytes on disk)", err, buf.Len())
	}
}

// A progressive JPEG keeps every DCT coefficient until its last scan: a
// 486 KB colour 6320x6320 file took 825 MB to decode. Its header alone
// must refuse it. The test file's start-of-frame is rewritten to claim
// that size; nothing past the header is read.
func TestRejectsProgressiveJPEGBombs(t *testing.T) {
	raw := readTestdata(t, "progressive.jpg")
	frame, ok := jpegFrameOf(raw)
	if !ok || !frame.progressive || len(frame.sampling) != 3 {
		t.Fatalf("jpegFrameOf(progressive.jpg) = %+v, %v", frame, ok)
	}
	if _, err := Process(raw); err != nil {
		t.Fatalf("the small original must still be accepted: %v", err)
	}
	bomb := withJPEGSize(t, raw, 6320, 6320)
	if _, err := Process(bomb); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("got %v, want ErrTooLarge", err)
	}
}

// withJPEGSize returns a copy of raw whose start-of-frame header claims
// w x h.
func withJPEGSize(t *testing.T, raw []byte, w, h int) []byte {
	t.Helper()
	out := bytes.Clone(raw)
	for pos := 2; pos+9 < len(out); pos++ {
		if out[pos] == 0xFF && (out[pos+1] == 0xC0 || out[pos+1] == 0xC2) {
			out[pos+5], out[pos+6] = byte(h>>8), byte(h)
			out[pos+7], out[pos+8] = byte(w>>8), byte(w)
			return out
		}
	}
	t.Fatal("no start-of-frame header")
	return nil
}

func TestDecodedBytesCountsProgressiveCoefficients(t *testing.T) {
	cfg := image.Config{ColorModel: color.YCbCrModel, Width: 4000, Height: 3000}
	baseline := decodedBytes(cfg, "jpeg", grayJPEG(t, 8, 8))
	progressive := decodedBytes(cfg, "jpeg", withJPEGSize(t, readTestdata(t, "progressive.jpg"), 4000, 3000))
	if baseline != 36_000_000 {
		t.Errorf("baseline = %d, want 3 bytes a pixel", baseline)
	}
	// 4:2:0 chroma: 1.5 coefficients a pixel, 4 bytes each, on top.
	if perPixel := float64(progressive) / 12e6; perPixel < 8.9 || perPixel > 9.2 {
		t.Errorf("progressive = %.2f bytes a pixel, want about 9", perPixel)
	}
}

func TestBoxFactor(t *testing.T) {
	tests := []struct{ w, h, want int }{
		{1280, 960, 1}, {2559, 100, 1}, {2560, 1920, 2}, {4000, 3000, 2},
		{3000, 4000, 2}, {6320, 6320, 4}, {12_000, 3000, 8},
	}
	for _, tt := range tests {
		if got := boxFactor(tt.w, tt.h, fullMax); got != tt.want {
			t.Errorf("boxFactor(%d, %d) = %d, want %d", tt.w, tt.h, got, tt.want)
		}
	}
}

// Every output pixel is the rounded mean of its 2x2 block, per channel.
func TestShrinkByBoxAverages(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 2*fullMax, 2))
	for i := range src.Pix {
		src.Pix[i] = uint8(i % 7 * 40)
	}
	got, ok := shrinkByBox(src, fullMax).(*image.RGBA)
	if !ok || got.Bounds().Dx() != fullMax || got.Bounds().Dy() != 1 {
		t.Fatalf("shrinkByBox gave %T %v", got, got.Bounds())
	}
	for x := range fullMax {
		for c := range 4 {
			at := func(px, py int) int { return int(src.Pix[src.PixOffset(px, py)+c]) }
			want := (at(2*x, 0) + at(2*x+1, 0) + at(2*x, 1) + at(2*x+1, 1) + 2) / 4
			if g := int(got.Pix[4*x+c]); g != want {
				t.Fatalf("pixel %d channel %d = %d, want %d", x, c, g, want)
			}
		}
	}
}

func encodeGIF(t *testing.T, w, h, frames int) []byte {
	t.Helper()
	g := &gif.GIF{}
	pal := color.Palette{color.Black, color.White}
	for i := range frames {
		img := image.NewPaletted(image.Rect(0, 0, w, h), pal)
		img.SetColorIndex(i%w, 0, 1)
		g.Image = append(g.Image, img)
		g.Delay = append(g.Delay, 5)
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, g); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestProcessKeepsAnimation(t *testing.T) {
	raw := append(encodeGIF(t, 40, 30, 4), []byte("smuggled payload")...)
	p, err := Process(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Animated || p.Width != 40 || p.Height != 30 {
		t.Fatalf("animated=%v size %dx%d", p.Animated, p.Width, p.Height)
	}
	g, err := gif.DecodeAll(bytes.NewReader(p.Full))
	if err != nil || len(g.Image) != 4 {
		t.Fatalf("re-encoded GIF: %v, %d frames", err, len(g.Image))
	}
	if bytes.Contains(p.Full, []byte("smuggled")) {
		t.Error("bytes after the trailer survived re-encoding")
	}
}

func TestProcessStillGIFBecomesJPEG(t *testing.T) {
	p, err := Process(encodeGIF(t, 40, 30, 1))
	if err != nil {
		t.Fatal(err)
	}
	if p.Animated {
		t.Fatal("a one-frame GIF must be a still")
	}
	dims(t, p.Full)
}

func TestGIFFramesRefusesBombsBeforeDecoding(t *testing.T) {
	frames, pixels, ok := gifFrames(encodeGIF(t, 50, 20, 7))
	if !ok || frames != 7 || pixels != 7*50*20 {
		t.Fatalf("frames=%d pixels=%d ok=%v", frames, pixels, ok)
	}
	if _, _, ok := gifFrames([]byte("GIF89a")); ok {
		t.Error("truncated header accepted")
	}
}

// quadrantsJPEG is 32x16 with red, green / blue, white quadrants, carrying
// a little-endian EXIF block whose only tag is the orientation.
func quadrantsJPEG(t *testing.T, orientation byte) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 32, 16))
	quad := []color.RGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}, {255, 255, 255, 255}}
	for y := range 16 {
		for x := range 32 {
			img.SetRGBA(x, y, quad[y/8*2+x/16])
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	tiff := []byte{'I', 'I', 42, 0, 8, 0, 0, 0, 1, 0, 0x12, 0x01, 3, 0, 1, 0, 0, 0, orientation, 0, 0, 0, 0, 0, 0, 0}
	seg := append([]byte("Exif\x00\x00"), tiff...)
	app1 := append([]byte{0xFF, 0xE1, 0, byte(len(seg) + 2)}, seg...)
	return append(append(append([]byte{}, buf.Bytes()[:2]...), app1...), buf.Bytes()[2:]...)
}

// A phone held upright saves a sideways picture plus a tag saying how to
// turn it; the stored copy must already be turned, as the tag is dropped.
func TestProcessAppliesEXIFOrientation(t *testing.T) {
	red, green, blue, white := color.RGBA{255, 0, 0, 255}, color.RGBA{0, 255, 0, 255}, color.RGBA{0, 0, 255, 255}, color.RGBA{255, 255, 255, 255}
	for _, tc := range []struct {
		orientation byte
		w, h        int
		topLeft     color.RGBA
	}{
		{1, 32, 16, red}, {2, 32, 16, green}, {3, 32, 16, white}, {4, 32, 16, blue},
		{5, 16, 32, red}, {6, 16, 32, blue}, {7, 16, 32, white}, {8, 16, 32, green},
	} {
		p, err := Process(quadrantsJPEG(t, tc.orientation))
		if err != nil {
			t.Fatal(err)
		}
		img, err := jpeg.Decode(bytes.NewReader(p.Full))
		if err != nil {
			t.Fatal(err)
		}
		r, g, b, _ := img.At(2, 2).RGBA()
		got := color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), 255}
		near := func(a, b uint8) bool { return a/128 == b/128 }
		if p.Width != tc.w || p.Height != tc.h || !near(got.R, tc.topLeft.R) || !near(got.G, tc.topLeft.G) || !near(got.B, tc.topLeft.B) {
			t.Errorf("orientation %d: %dx%d top-left %v, want %dx%d %v", tc.orientation, p.Width, p.Height, got, tc.w, tc.h, tc.topLeft)
		}
	}
}

func TestEXIFOrientationIgnoresDamage(t *testing.T) {
	good := quadrantsJPEG(t, 6)
	for name, raw := range map[string][]byte{
		"no EXIF":        encodePNG(t, 4, 4),
		"cut in the tag": good[:30],
		"bad value":      quadrantsJPEG(t, 9),
	} {
		if got := exifOrientation(raw); got != 1 {
			t.Errorf("%s: orientation %d, want 1", name, got)
		}
	}
}
