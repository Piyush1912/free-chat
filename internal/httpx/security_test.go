package httpx

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSecurityHeadersOnEveryResponse(t *testing.T) {
	h := SecurityHeaders(ContentSecurityPolicy("https://drift.example"), true)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/terms", nil))
	want := map[string]string{
		"X-Frame-Options":        "DENY",
		"Referrer-Policy":        "same-origin",
		"X-Content-Type-Options": "nosniff",
	}
	for k, v := range want {
		if got := rec.Header().Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
	csp := rec.Header().Get("Content-Security-Policy")
	for _, part := range []string{"default-src 'self'", "connect-src 'self' wss://drift.example", "frame-ancestors 'none'",
		"object-src 'none'", "base-uri 'none'", "form-action 'self'", "img-src 'self' blob: data:", "font-src 'self'"} {
		if !strings.Contains(csp, part) {
			t.Errorf("policy missing %q: %s", part, csp)
		}
	}
	// Whole keywords: 'wasm-unsafe-eval' (compiling WebAssembly, for the
	// face detector) is allowed; JavaScript eval and inline scripts are not.
	for _, banned := range []string{"'unsafe-inline'", "'unsafe-eval'", "'unsafe-hashes'"} {
		if strings.Contains(csp, banned) {
			t.Errorf("policy allows %s: %s", banned, csp)
		}
	}
	if !strings.Contains(csp, "script-src 'self' 'wasm-unsafe-eval';") {
		t.Errorf("scripts must come only from this origin: %s", csp)
	}
}

func TestSocketOrigin(t *testing.T) {
	for in, want := range map[string]string{
		"https://drift.example/": "wss://drift.example",
		"http://localhost:8080":  "ws://localhost:8080",
		"":                       "",
	} {
		if got := socketOrigin(in); got != want {
			t.Errorf("socketOrigin(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNoStore(t *testing.T) {
	rec := httptest.NewRecorder()
	NoStore(func(http.ResponseWriter, *http.Request) {})(rec, httptest.NewRequest(http.MethodGet, "/me", nil))
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q", got)
	}
}

// HSTS goes out only when the site is served over HTTPS.
func TestStrictTransportSecurity(t *testing.T) {
	for _, https := range []bool{true, false} {
		h := SecurityHeaders("default-src 'self'", https)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		got := rec.Header().Get("Strict-Transport-Security")
		if want := map[bool]string{true: "max-age=31536000", false: ""}[https]; got != want {
			t.Errorf("https=%v: Strict-Transport-Security = %q, want %q", https, got, want)
		}
	}
}

func TestNoIndex(t *testing.T) {
	rec := httptest.NewRecorder()
	NoIndex(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})).ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if got := rec.Header().Get("X-Robots-Tag"); got != "noindex, nofollow" {
		t.Fatalf("X-Robots-Tag = %q", got)
	}
}
