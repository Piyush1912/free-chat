package media

import (
	"bytes"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// peakHeap runs fn and returns the most heap it saw in use, sampled every
// 100 microseconds. A sample can miss a short spike, so the result is a
// floor; it is what the upload memory limits are checked against.
func peakHeap(fn func()) uint64 {
	runtime.GC()
	var base runtime.MemStats
	runtime.ReadMemStats(&base)
	var peak atomic.Uint64
	done := make(chan struct{})
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		var m runtime.MemStats
		tick := time.NewTicker(100 * time.Microsecond)
		defer tick.Stop()
		for {
			runtime.ReadMemStats(&m)
			if m.HeapAlloc > peak.Load() {
				peak.Store(m.HeapAlloc)
			}
			select {
			case <-done:
				return
			case <-tick.C:
			}
		}
	}()
	fn()
	close(done)
	<-stopped
	return max(peak.Load(), base.HeapAlloc) - base.HeapAlloc
}

// photoJPEG is a stand-in for a phone photo: smooth colour with fine
// detail, so both the resize filter and the JPEG encoder have work to do.
func photoJPEG(t testing.TB, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			i := img.PixOffset(x, y)
			img.Pix[i] = uint8(x * 255 / w)
			img.Pix[i+1] = uint8(y * 255 / h)
			img.Pix[i+2] = uint8((x ^ y) & 0xFF) // fine detail that aliases if resized badly
			img.Pix[i+3] = 255
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestProcessPeakHeap measures the memory one upload takes. Files named in
// MEDIA_PEAK_FILES (comma separated) are measured too, for checking real
// photos by hand.
func TestProcessPeakHeap(t *testing.T) {
	if testing.Short() {
		t.Skip("decodes a 12 MP photo")
	}
	files := map[string][]byte{"generated 4000x3000": photoJPEG(t, 4000, 3000)}
	for _, name := range strings.Split(os.Getenv("MEDIA_PEAK_FILES"), ",") {
		if name == "" {
			continue
		}
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		files[filepath.Base(name)] = raw
	}
	for name, raw := range files {
		var err error
		peak := peakHeap(func() { _, err = Process(raw) })
		t.Logf("%s (%d KB): peak heap %d MB, err %v", name, len(raw)>>10, peak>>20, err)
	}
}

func BenchmarkProcessPhoto(b *testing.B) {
	raw := photoJPEG(b, 4000, 3000)
	var peak uint64
	for b.Loop() {
		p := peakHeap(func() {
			if _, err := Process(raw); err != nil {
				b.Fatal(err)
			}
		})
		peak = max(peak, p)
	}
	b.ReportMetric(float64(peak>>20), "peak-MB")
}
