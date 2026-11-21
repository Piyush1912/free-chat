package httpx

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/andybalholm/brotli"
)

// Pooled compressors must not leak one body into the next.
func TestGzippedRoundTrip(t *testing.T) {
	for _, body := range []string{strings.Repeat("<path d='M 1 2 L 3 4'/>", 300), strings.Repeat("abc ", 2000), "short"} {
		gz := gzipped([]byte(body))
		zr, err := gzip.NewReader(bytes.NewReader(gz))
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(zr)
		if err != nil || string(got) != body {
			t.Fatalf("round trip: %v, %d bytes back of %d", err, len(got), len(body))
		}
	}
}

// Every cached response (faces, static files, pages) is compressed once
// on its way into a cache; a face is about 8.5 KB of SVG.
func BenchmarkNewPayload(b *testing.B) {
	body := []byte(strings.Repeat(`<path d="M 100 51.2 C 118.1 51.2 133 63.3 133 84.6" fill="#0A0B0E"/>`, 120))
	b.ReportAllocs()
	for b.Loop() {
		NewPayload("image/svg+xml", body)
	}
}

func TestEncodedForNegotiatesAcceptEncoding(t *testing.T) {
	text := []byte(strings.Repeat("function drift() { return 'room'; }\n", 200))
	both := NewBrotliPayload("text/javascript", text, BrotliFast)
	gzipOnly := NewPayload("text/javascript", text)
	for _, tc := range []struct {
		name, header string
		p            Payload
		want         string
	}{
		{"missing header", "", both, ""},
		{"identity", "identity", both, ""},
		{"gzip", "gzip", both, "gzip"},
		{"br", "br", both, "br"},
		{"browser default", "gzip, deflate, br, zstd", both, "br"},
		{"br refused", "gzip, br;q=0", both, "gzip"},
		{"br refused with spaces", "br ; q=0.0, gzip", both, "gzip"},
		{"both refused", "br;q=0, gzip;q=0", both, ""},
		{"gzip ranked higher", "br;q=0.5, gzip;q=0.8", both, "gzip"},
		{"br ranked higher", "gzip;q=0.5, br;q=0.8", both, "br"},
		{"tie goes to br", "gzip;q=0.7, br;q=0.7", both, "br"},
		{"star", "*", both, "br"},
		{"star with br refused", "*, br;q=0", both, "gzip"},
		{"star refused", "*;q=0", both, ""},
		{"upper case", "BR, GZIP", both, "br"},
		{"malformed q", "br;q=high, gzip", both, "gzip"},
		{"no brotli copy", "br, gzip", gzipOnly, "gzip"},
		{"only br accepted, no brotli copy", "br", gzipOnly, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body, enc, etag := tc.p.encodedFor(tc.header)
			want := map[string][]byte{"": tc.p.Body, "gzip": tc.p.Gzip, "br": tc.p.Brotli}[tc.want]
			if enc != tc.want || !bytes.Equal(body, want) || etag == "" {
				t.Fatalf("encodedFor(%q) = %q (etag %s), want %q", tc.header, enc, etag, tc.want)
			}
		})
	}
}

func TestBrotliRoundTrip(t *testing.T) {
	body := strings.Repeat("<path d='M 1 2 L 3 4'/>", 300)
	for _, quality := range []int{BrotliFast, BrotliBest} {
		p := NewBrotliPayload("image/svg+xml", []byte(body), quality)
		if p.Brotli == nil || len(p.Brotli) >= len(p.Gzip) {
			t.Fatalf("quality %d: brotli %d bytes, gzip %d", quality, len(p.Brotli), len(p.Gzip))
		}
		got, err := io.ReadAll(brotli.NewReader(bytes.NewReader(p.Brotli)))
		if err != nil || string(got) != body {
			t.Fatalf("quality %d round trip: %v, %d bytes back of %d", quality, err, len(got), len(body))
		}
	}
}

// Faces and pages are built per request or on a cache miss, where Brotli
// would cost more than it saves; binary bodies never compress.
func TestBrotliOnlyWhenAskedAndText(t *testing.T) {
	text := []byte(strings.Repeat("abc ", 2000))
	if p := NewPayload("text/html", text); p.Brotli != nil || p.Gzip == nil {
		t.Fatal("NewPayload must compress with gzip only")
	}
	if p := NewBrotliPayload("image/png", text, BrotliBest); p.Brotli != nil || p.Gzip != nil {
		t.Fatal("binary types must stay uncompressed")
	}
}

func TestServeGivesEachEncodingItsOwnETag(t *testing.T) {
	p := NewBrotliPayload("text/css", []byte(strings.Repeat("body { color: red; }\n", 200)), BrotliFast)
	tags := map[string]string{}
	for _, ae := range []string{"", "gzip", "br"} {
		rec := serve(p, map[string]string{"Accept-Encoding": ae})
		if rec.Header().Get("Content-Encoding") != ae || rec.Header().Get("Vary") != "Accept-Encoding" {
			t.Fatalf("%q: headers %v", ae, rec.Header())
		}
		tags[ae] = rec.Header().Get("ETag")
	}
	if len(tags) != 3 || tags[""] == tags["gzip"] || tags["gzip"] == tags["br"] || tags[""] == tags["br"] {
		t.Fatalf("ETags must differ per encoding: %v", tags)
	}
	if rec := serve(p, map[string]string{"Accept-Encoding": "br", "If-None-Match": tags["br"]}); rec.Code != http.StatusNotModified {
		t.Fatalf("matching br ETag: %d", rec.Code)
	}
	if rec := serve(p, map[string]string{"Accept-Encoding": "gzip", "If-None-Match": tags["br"]}); rec.Code != http.StatusOK || rec.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("br ETag must not validate the gzip copy: %d", rec.Code)
	}
}

func serve(p Payload, header map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	p.Serve(rec, req)
	return rec
}

// Negotiation runs on every static request and must not allocate.
func BenchmarkEncodedFor(b *testing.B) {
	p := NewBrotliPayload("text/javascript", []byte(strings.Repeat("let a = 1;\n", 500)), BrotliFast)
	b.ReportAllocs()
	for b.Loop() {
		p.encodedFor("gzip, deflate, br, zstd")
	}
}

// The bundle's Brotli copy is built at startup and on every rebuild.
func BenchmarkNewBrotliPayload(b *testing.B) {
	body := []byte(strings.Repeat(`function feedLine(e){return e.name+" said "+e.text}`, 1700))
	for _, quality := range []int{BrotliFast, BrotliBest} {
		b.Run(strconv.Itoa(quality), func(b *testing.B) {
			for b.Loop() {
				NewBrotliPayload("text/javascript", body, quality)
			}
		})
	}
}
