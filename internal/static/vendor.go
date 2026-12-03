package static

import (
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// vendorTypes are the files /vendor/ may serve, by extension. Anything else
// is a 404, so the folder cannot leak what make put beside them.
// application/wasm matters: browsers compile WebAssembly while it
// downloads only when the type says so.
var vendorTypes = map[string]string{
	".mjs":    "text/javascript; charset=utf-8",
	".js":     "text/javascript; charset=utf-8",
	".wasm":   "application/wasm",
	".tflite": "application/octet-stream",
}

// Vendor serves third-party files the browser loads on demand (the
// MediaPipe face detector, `make mediapipe`) from dir, so they come from
// Drift itself and not a third party. Paths carry the version, so files
// are cached for a year. A browser that accepts gzip gets the .gz made
// beside each file (the runtime is 14.6 MB, 4.1 MB gzipped). Directories
// are never listed.
func Vendor(dir string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := path.Clean("/" + r.PathValue("file"))
		ctype, ok := vendorTypes[path.Ext(name)]
		if !ok || strings.Contains(name, "..") {
			http.NotFound(w, r)
			return
		}
		file := filepath.Join(dir, filepath.FromSlash(name))
		h := w.Header()
		h.Set("Content-Type", ctype)
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
		h.Add("Vary", "Accept-Encoding")
		if acceptsGzip(r) {
			if st, err := os.Stat(file + ".gz"); err == nil && st.Mode().IsRegular() {
				h.Set("Content-Encoding", "gzip")
				http.ServeFile(w, r, file+".gz")
				return
			}
		}
		if st, err := os.Stat(file); err != nil || !st.Mode().IsRegular() {
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, file)
	})
}

func acceptsGzip(r *http.Request) bool {
	for _, part := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		if name, _, _ := strings.Cut(strings.TrimSpace(part), ";"); name == "gzip" {
			return true
		}
	}
	return false
}
