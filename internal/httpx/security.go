package httpx

import (
	"net/http"
	"strings"
)

// gifHosts serve the previews in the GIF picker. The browser loads them
// directly, so they must be allowed as images; imported GIFs are served by
// Drift itself.
const gifHosts = "https://*.giphy.com https://*.tenor.com"

// ContentSecurityPolicy is the policy every response carries. Scripts,
// styles, fonts, workers and connections may only come from Drift itself,
// so injected markup cannot load or run anything. Images also allow blob:
// (private photos are drawn from fetched blobs) and data:.
//
// The JSON-LD blocks in index.html and the site pages need no hash: a
// <script type="application/ld+json"> is data, which browsers never run,
// so script-src does not apply to it.
//
// publicURL adds the socket's origin to connect-src. Newer browsers already
// count same-host ws: and wss: as 'self'; older ones (Safari before 15.4)
// need it spelled out. Without a public URL (development) 'self' is used.
func ContentSecurityPolicy(publicURL string) string {
	connect := "'self'"
	if socket := socketOrigin(publicURL); socket != "" {
		connect += " " + socket
	}
	// 'wasm-unsafe-eval' lets pages compile WebAssembly, which the face
	// detector for photo blur needs (web/media/blur.js); it still allows
	// scripts only from this origin, and no eval of strings. media-src
	// allows blob: for voice notes, fetched with the session token and
	// played from memory, like photos (web/media/voice.js).
	return "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; img-src 'self' blob: data: " + gifHosts +
		"; media-src 'self' blob:; font-src 'self'; connect-src " + connect +
		"; frame-ancestors 'none'; object-src 'none'; base-uri 'none'; form-action 'self'"
}

// socketOrigin turns https://drift.example into wss://drift.example.
func socketOrigin(publicURL string) string {
	origin := strings.TrimRight(publicURL, "/")
	if rest, ok := strings.CutPrefix(origin, "https://"); ok {
		return "wss://" + rest
	}
	if rest, ok := strings.CutPrefix(origin, "http://"); ok {
		return "ws://" + rest
	}
	return ""
}

// SecurityHeaders sets the browser protections on every response: the
// content policy, no framing (clickjacking), no MIME sniffing, and no
// full URLs leaking to other sites in the Referer header. With https (the
// public address is https://), browsers are also told to use HTTPS only
// for the next year (HSTS), so nobody can be talked down to plain HTTP;
// browsers ignore that header on a plain HTTP page, such as development.
func SecurityHeaders(policy string, https bool) func(http.Handler) http.Handler {
	// Every request runs this, so the values are built once and shared:
	// Header.Set would allocate a fresh slice per header per request. The
	// slices have capacity 1, so a later Add copies instead of writing here.
	csp, deny, sameOrigin, nosniff := []string{policy}, []string{"DENY"}, []string{"same-origin"}, []string{"nosniff"}
	var hsts []string
	if https {
		hsts = []string{"max-age=31536000"}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h["Content-Security-Policy"] = csp
			h["X-Frame-Options"] = deny
			h["Referrer-Policy"] = sameOrigin
			h["X-Content-Type-Options"] = nosniff
			if hsts != nil {
				h["Strict-Transport-Security"] = hsts
			}
			next.ServeHTTP(w, r)
		})
	}
}

// NoIndex keeps search engines off every page, for a staging server: a
// second copy of the site in search results would compete with the real
// one and leak test data.
func NoIndex(next http.Handler) http.Handler {
	noindex := []string{"noindex, nofollow"}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header()["X-Robots-Tag"] = noindex
		next.ServeHTTP(w, r)
	})
}

// NoStore keeps a response out of every cache. Signed-in answers carry
// personal data (GET /me has the email) or a token, which must never be
// kept by a shared proxy or the browser's disk cache. A handler that needs
// a different policy sets its own after this.
func NoStore(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next(w, r)
	}
}
