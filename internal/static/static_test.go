package static

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andybalholm/brotli"
)

func newSite(t *testing.T) (string, *Server) {
	t.Helper()
	root := t.TempDir()
	for name, body := range map[string]string{
		"index.html":    "<!doctype html><title>Drift</title>",
		"app.js":        strings.Repeat("console.log('drift');\n", 200),
		"flags/in.svg":  strings.Repeat("<svg><rect/></svg>", 50),
		"../secret.txt": "nope",
	} {
		file := filepath.Join(root, "web", name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(root, "web"), New(filepath.Join(root, "web"))
}

func get(s *Server, target string, header map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
}

func TestServesGzipToClientsThatAcceptIt(t *testing.T) {
	_, s := newSite(t)
	rec := get(s, "/app.js", map[string]string{"Accept-Encoding": "gzip"})
	if rec.Header().Get("Content-Encoding") != "gzip" || rec.Header().Get("Vary") != "Accept-Encoding" {
		t.Fatalf("headers: %v", rec.Header())
	}
	zr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	plain, _ := io.ReadAll(zr)
	if !bytes.HasPrefix(plain, []byte("console.log")) {
		t.Fatalf("body: %q", plain[:20])
	}
	if rec := get(s, "/app.js", nil); rec.Header().Get("Content-Encoding") != "" {
		t.Fatal("no Accept-Encoding must get plain text")
	}
}

func TestServesBrotliOverGzip(t *testing.T) {
	_, s := newSite(t)
	rec := get(s, "/app.js", map[string]string{"Accept-Encoding": "gzip, deflate, br"})
	if rec.Header().Get("Content-Encoding") != "br" || rec.Header().Get("Vary") != "Accept-Encoding" {
		t.Fatalf("headers: %v", rec.Header())
	}
	plain, err := io.ReadAll(brotli.NewReader(rec.Body))
	if err != nil || string(plain) != strings.Repeat("console.log('drift');\n", 200) {
		t.Fatalf("brotli body: %v %q", err, plain)
	}
}

func TestRevalidatesAppFilesButKeepsFlagsForAYear(t *testing.T) {
	_, s := newSite(t)
	if cc := get(s, "/", nil).Header().Get("Cache-Control"); cc != "no-cache" {
		t.Fatalf("index: %q", cc)
	}
	if cc := get(s, "/flags/in.svg", nil).Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Fatalf("flag: %q", cc)
	}
	etag := get(s, "/app.js", nil).Header().Get("ETag")
	if rec := get(s, "/app.js", map[string]string{"If-None-Match": etag}); rec.Code != http.StatusNotModified || rec.Body.Len() != 0 {
		t.Fatalf("revalidation: %d, %d bytes", rec.Code, rec.Body.Len())
	}
}

func TestPicksUpEditsOnDisk(t *testing.T) {
	root, s := newSite(t)
	before := get(s, "/app.js", nil).Header().Get("ETag")
	file := filepath.Join(root, "app.js")
	if err := os.WriteFile(file, []byte("console.log('new');"), 0o644); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Second)
	if err := os.Chtimes(file, later, later); err != nil {
		t.Fatal(err)
	}
	rec := get(s, "/app.js", nil)
	if rec.Header().Get("ETag") == before || rec.Body.String() != "console.log('new');" {
		t.Fatalf("stale file served: %q", rec.Body.String())
	}
}

func TestStaysInsideRoot(t *testing.T) {
	_, s := newSite(t)
	for _, target := range []string{"/../secret.txt", "/flags/../../secret.txt", "/missing.js"} {
		if rec := get(s, target, nil); rec.Code != http.StatusNotFound {
			t.Fatalf("%s: %d", target, rec.Code)
		}
	}
}

// TestVendorServesOnlyKnownFiles checks /vendor/ sends gzip when asked,
// with the WebAssembly type, and refuses unknown types, folders and paths
// that climb out.
func TestVendorServesOnlyKnownFiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "1.0", "wasm"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"1.0/wasm/x.wasm": "plain", "1.0/wasm/x.wasm.gz": "zipped", "1.0/notes.txt": "no", "../secret.wasm": "no"} {
		_ = os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /vendor/mediapipe/{file...}", Vendor(dir))
	get := func(p, enc string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", p, nil)
		if enc != "" {
			r.Header.Set("Accept-Encoding", enc)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	if w := get("/vendor/mediapipe/1.0/wasm/x.wasm", "br, gzip"); w.Code != 200 || w.Body.String() != "zipped" ||
		w.Header().Get("Content-Encoding") != "gzip" || w.Header().Get("Content-Type") != "application/wasm" {
		t.Errorf("gzip: %d %q %v", w.Code, w.Body.String(), w.Header())
	}
	if w := get("/vendor/mediapipe/1.0/wasm/x.wasm", ""); w.Code != 200 || w.Body.String() != "plain" || w.Header().Get("Content-Encoding") != "" {
		t.Errorf("plain: %d %q", w.Code, w.Body.String())
	}
	for _, p := range []string{"/vendor/mediapipe/1.0/notes.txt", "/vendor/mediapipe/1.0/wasm/", "/vendor/mediapipe/../secret.wasm", "/vendor/mediapipe/1.0/missing.wasm"} {
		if w := get(p, "gzip"); w.Code == 200 {
			t.Errorf("%s served: %q", p, w.Body.String())
		}
	}
}

// A live site trusts its last look at the disk for a second, so a hot
// file and a made-up path both cost no disk call per request.
func TestLiveSiteTrustsRecentLookAtDisk(t *testing.T) {
	root, s := newSite(t)
	s.recheck = time.Hour
	if rec := get(s, "/app.js", nil); rec.Code != http.StatusOK {
		t.Fatalf("first get: %d", rec.Code)
	}
	if rec := get(s, "/later.js", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("missing: %d", rec.Code)
	}
	if err := os.Remove(filepath.Join(root, "app.js")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "later.js"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if rec := get(s, "/app.js", nil); rec.Code != http.StatusOK {
		t.Fatalf("cached file went to disk: %d", rec.Code)
	}
	if rec := get(s, "/later.js", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("missing path went to disk: %d", rec.Code)
	}
}

// Development looks at the disk every time, so an edit shows at once.
func TestDevelopmentLooksAtDiskEveryTime(t *testing.T) {
	root, s := newSite(t)
	get(s, "/app.js", nil)
	if err := os.Remove(filepath.Join(root, "app.js")); err != nil {
		t.Fatal(err)
	}
	if rec := get(s, "/app.js", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("deleted file still served: %d", rec.Code)
	}
}
