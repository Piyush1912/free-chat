package media

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
	"time"
)

func grayJPEG(t testing.TB, w, h int) []byte {
	t.Helper()
	img := image.NewGray(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = 128
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestViewerLabel(t *testing.T) {
	at := time.Date(2026, 11, 15, 1, 42, 0, 0, time.UTC)
	if got, want := viewerLabel("rahul", 48213, at), "rahul · #48213 · 15 Nov 01:42"; got != want {
		t.Errorf("viewerLabel = %q, want %q", got, want)
	}
}

// TestMarkCoversEveryQuarter checks the mark survives a crop: each quarter
// of the image must differ from the unmarked original somewhere.
func TestMarkCoversEveryQuarter(t *testing.T) {
	for _, size := range []image.Point{{1280, 960}, {320, 240}, {200, 900}} {
		src := grayJPEG(t, size.X, size.Y)
		out, err := markForViewer(src, viewerLabel("rahul", 48213, time.Unix(0, 0)))
		if err != nil {
			t.Fatalf("%v: markForViewer: %v", size, err)
		}
		img, err := jpeg.Decode(bytes.NewReader(out))
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Size() != size {
			t.Fatalf("size = %v, want %v", img.Bounds().Size(), size)
		}
		w, h := size.X/2, size.Y/2
		for _, q := range []image.Rectangle{
			image.Rect(0, 0, w, h), image.Rect(w, 0, size.X, h),
			image.Rect(0, h, w, size.Y), image.Rect(w, h, size.X, size.Y),
		} {
			if !hasMark(img, q) {
				t.Errorf("%v: quarter %v carries no mark", size, q)
			}
		}
	}
}

func hasMark(img image.Image, r image.Rectangle) bool {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			g := color.GrayModel.Convert(img.At(x, y)).(color.Gray).Y
			if g > 140 || g < 116 {
				return true
			}
		}
	}
	return false
}

func TestMarkRejectsNonJPEG(t *testing.T) {
	if _, err := markForViewer([]byte("not a jpeg"), "x"); err == nil {
		t.Error("markForViewer accepted garbage")
	}
}

func BenchmarkMarkForViewer(b *testing.B) {
	src := grayJPEG(b, 1280, 960)
	label := viewerLabel("rahul", 48213, time.Unix(0, 0))
	b.ReportAllocs()
	for b.Loop() {
		if _, err := markForViewer(src, label); err != nil {
			b.Fatal(err)
		}
	}
}
