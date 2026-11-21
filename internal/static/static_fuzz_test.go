package static

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// FuzzServePath asks the file server for arbitrary paths. Whatever the
// encoding, dots or slashes, it must never answer with a file outside its
// root.
func FuzzServePath(f *testing.F) {
	for _, seed := range []string{
		"/", "/app.js", "/../secret.txt", "/..%2fsecret.txt", "/%2e%2e/secret.txt", "/%252e%252e/secret.txt",
		"/..\\secret.txt", "/....//secret.txt", "/flags/../../secret.txt", "//secret.txt", "/./../secret.txt",
		"/index.html%00", "/flags/", "/%c0%ae%c0%ae/secret.txt",
	} {
		f.Add(seed)
	}
	root := f.TempDir()
	web := filepath.Join(root, "web")
	for name, body := range map[string]string{
		"web/index.html": "<!doctype html>", "web/app.js": "console.log(1)", "web/flags/in.svg": "<svg/>", "secret.txt": "nope",
	} {
		file := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			f.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
			f.Fatal(err)
		}
	}
	s := New(web)
	f.Fuzz(func(t *testing.T, path string) {
		u, err := url.Parse("http://drift.test" + path)
		if err != nil || !strings.HasPrefix(u.Path, "/") {
			return // not a request a client could send
		}
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.URL = u
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, req)
		if rec.Code == http.StatusOK && strings.Contains(rec.Body.String(), "nope") {
			t.Fatalf("%q served a file outside the root", path)
		}
	})
}
