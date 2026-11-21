package httpx

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/andybalholm/brotli"
)

// Brotli qualities. Best is for bodies compressed once and served for the
// life of the process (the app files): it is about 8% smaller than gzip
// on the bundle but takes about 100 ms for 90 KB. Fast is close to gzip's
// cost and size, for larger files where Best would stall a request.
const (
	BrotliBest = brotli.BestCompression
	BrotliFast = 6
)

// Payload is a response body prepared once and served many times: the
// static files and the rendered faces. Compressing and hashing at build
// time keeps both off the request path.
//
// Each encoding is a different set of bytes, so each gets its own strong
// ETag. A cache that stored the gzip copy must not be told by a 304 that
// it matches the plain copy.
type Payload struct {
	Type   string
	ETag   string // of Body
	Body   []byte
	Gzip   []byte // nil when compressing does not pay
	Brotli []byte // nil unless asked for and smaller than Gzip

	gzipTag, brotliTag string
}

// NewPayload compresses text with gzip only. Payloads built per request or
// on a cache miss use it, since Brotli costs more than it saves there.
func NewPayload(contentType string, body []byte) Payload {
	sum := sha256.Sum256(body)
	tag := hex.EncodeToString(sum[:8])
	p := Payload{Type: contentType, Body: body, ETag: `"` + tag + `"`}
	if isText(contentType) {
		if gz := gzipped(body); len(gz) < len(body)*9/10 {
			p.Gzip = gz
			p.gzipTag = `"` + tag + `-gz"`
		}
	}
	return p
}

// NewBrotliPayload is NewPayload plus a Brotli copy at quality, for
// payloads built once and served many times.
func NewBrotliPayload(contentType string, body []byte, quality int) Payload {
	p := NewPayload(contentType, body)
	if p.Gzip == nil {
		return p // not text, or too small to compress
	}
	if br := brotlied(body, quality); br != nil && len(br) < len(p.Gzip) {
		p.Brotli = br
		p.brotliTag = strings.TrimSuffix(p.ETag, `"`) + `-br"`
	}
	return p
}

// Size is what the payload holds in memory, for caches with a byte budget.
func (p Payload) Size() int { return len(p.Body) + len(p.Gzip) + len(p.Brotli) }

// Serve writes p in the best encoding the client accepts, or 304 when the
// browser already has that copy. The caller sets Cache-Control first.
func (p Payload) Serve(w http.ResponseWriter, r *http.Request) {
	body, encoding, etag := p.encodedFor(r.Header.Get("Accept-Encoding"))
	h := w.Header()
	h.Set("Content-Type", p.Type)
	h.Set("Vary", "Accept-Encoding")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("ETag", etag)
	if etagMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	if encoding != "" {
		h.Set("Content-Encoding", encoding)
	}
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
}

// encodedFor picks the copy to send for an Accept-Encoding header: the
// one the client ranks highest, and Brotli over gzip on a tie because it
// is smaller.
func (p Payload) encodedFor(acceptEncoding string) (body []byte, encoding, etag string) {
	br, gz := encodingQualities(acceptEncoding)
	switch {
	case p.Brotli != nil && br > 0 && br >= gz:
		return p.Brotli, "br", p.brotliTag
	case p.Gzip != nil && gz > 0:
		return p.Gzip, "gzip", p.gzipTag
	}
	return p.Body, "", p.ETag
}

// encodingQualities returns the q value an Accept-Encoding header gives
// br and gzip: 1 when listed without q, the "*" value when not listed,
// and 0 when refused or absent. It runs on every static request, so it
// walks the header without allocating.
func encodingQualities(header string) (br, gz float64) {
	br, gz = -1, -1
	star := 0.0
	for rest := header; rest != ""; {
		var part string
		part, rest, _ = strings.Cut(rest, ",")
		name, params, _ := strings.Cut(part, ";")
		q := qValue(params)
		switch name = strings.TrimSpace(name); {
		case strings.EqualFold(name, "br"):
			br = q
		case strings.EqualFold(name, "gzip"), strings.EqualFold(name, "x-gzip"):
			gz = q
		case name == "*":
			star = q
		}
	}
	if br < 0 {
		br = star
	}
	if gz < 0 {
		gz = star
	}
	return br, gz
}

// qValue reads the q parameter of one Accept-Encoding entry. A missing
// q means 1; a malformed one means 0, so a broken header never gets an
// encoding it may not decode.
func qValue(params string) float64 {
	for rest := params; rest != ""; {
		var param string
		param, rest, _ = strings.Cut(rest, ";")
		key, value, _ := strings.Cut(strings.TrimSpace(param), "=")
		if !strings.EqualFold(strings.TrimSpace(key), "q") {
			continue
		}
		q, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err != nil || q < 0 || q > 1 {
			return 0
		}
		return q
	}
	return 1
}

func isText(ctype string) bool {
	return strings.HasPrefix(ctype, "text/") || strings.Contains(ctype, "javascript") ||
		strings.Contains(ctype, "json") || strings.Contains(ctype, "svg")
}

// gzipWriters reuses compressors: a new one allocates about 800 KB of
// state, which was most of the cost of caching a face on a miss.
var gzipWriters = sync.Pool{New: func() any {
	zw, _ := gzip.NewWriterLevel(io.Discard, gzip.BestCompression) // the level is valid
	return zw
}}

func gzipped(body []byte) []byte {
	var buf bytes.Buffer
	buf.Grow(len(body) / 3)
	zw := gzipWriters.Get().(*gzip.Writer)
	defer gzipWriters.Put(zw)
	zw.Reset(&buf)
	if _, err := zw.Write(body); err != nil {
		return nil
	}
	if err := zw.Close(); err != nil {
		return nil
	}
	return buf.Bytes()
}

// brotlied is not pooled like gzipped: it runs once per app file version,
// not once per cache miss.
func brotlied(body []byte, quality int) []byte {
	var buf bytes.Buffer
	buf.Grow(len(body) / 3)
	bw := brotli.NewWriterLevel(&buf, quality)
	if _, err := bw.Write(body); err != nil {
		return nil
	}
	if err := bw.Close(); err != nil {
		return nil
	}
	return buf.Bytes()
}

func etagMatches(header, etag string) bool {
	if header == "" {
		return false
	}
	for _, candidate := range strings.Split(header, ",") {
		candidate = strings.TrimPrefix(strings.TrimSpace(candidate), "W/")
		if candidate == etag || candidate == "*" {
			return true
		}
	}
	return false
}
