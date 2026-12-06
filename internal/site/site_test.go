package site

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
)

func serve(t *testing.T, cfg Config) func(path string) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	if err := Routes(mux, cfg); err != nil {
		t.Fatal(err)
	}
	return func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Host = "drift.test"
		mux.ServeHTTP(rec, req)
		return rec
	}
}

var ldScript = regexp.MustCompile(`(?s)<script type="application/ld\+json">(.*?)</script>`)

var placeholder = regexp.MustCompile(`\{(operator|contact|jurisdiction|retention)\}`)

func TestEveryPageRenders(t *testing.T) {
	get := serve(t, Config{Operator: "Drift Ltd", Contact: "hello@drift.test", Jurisdiction: "England and Wales", Retention: 7 * 24 * time.Hour})
	for _, p := range Pages() {
		t.Run(p.Path, func(t *testing.T) {
			rec := get(p.Path)
			body := rec.Body.String()
			if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
				t.Fatalf("status %d, type %s", rec.Code, rec.Header().Get("Content-Type"))
			}
			for _, want := range []string{"<title>" + escape(p.Title) + "</title>", `<link rel="canonical" href="` + p.Path + `">`, "<h1>" + escape(p.H1) + "</h1>"} {
				if !strings.Contains(body, want) {
					t.Errorf("missing %s", want)
				}
			}
			if placeholder.MatchString(body) {
				t.Error("a placeholder was left unfilled")
			}
			m := ldScript.FindStringSubmatch(body)
			var ld map[string]any
			if m == nil || json.Unmarshal([]byte(m[1]), &ld) != nil {
				t.Errorf("structured data missing or not JSON: %v", m)
			}
			if len(p.Title) > 70 || len(p.Description) > 170 {
				t.Errorf("title %d or description %d characters is too long for search results", len(p.Title), len(p.Description))
			}
		})
	}
}

func escape(s string) string { return strings.ReplaceAll(s, "'", "&#39;") }

func TestLegalPagesShowMissingDetails(t *testing.T) {
	body := serve(t, Config{Retention: 24 * time.Hour})("/terms").Body.String()
	if !strings.Contains(body, "[to be added]") || !strings.Contains(body, "after 1 day") {
		t.Error("an empty operator detail must show as [to be added]")
	}
}

func TestRobotsAndSitemap(t *testing.T) {
	get := serve(t, Config{PublicURL: "https://drift.example"})
	robots := get("/robots.txt").Body.String()
	for _, want := range []string{"Disallow: /media/", "Disallow: /avatar/", "Disallow: /healthz", "Sitemap: https://drift.example/sitemap.xml"} {
		if !strings.Contains(robots, want) {
			t.Errorf("robots.txt missing %q", want)
		}
	}
	sitemap := get("/sitemap.xml").Body.String()
	for _, p := range append(Pages(), Page{Path: "/"}) {
		if !strings.Contains(sitemap, "<loc>https://drift.example"+p.Path+"</loc>") {
			t.Errorf("sitemap missing %s", p.Path)
		}
	}
	if want := "<loc>https://drift.example/</loc><lastmod>" + newestUpdate(Pages()) + "</lastmod>"; !strings.Contains(sitemap, want) {
		t.Errorf("sitemap home page wants %q", want)
	}
	if !strings.Contains(get("/terms").Body.String(), `<meta name="rating" content="adult">`) {
		t.Error("public pages must say they are for adults")
	}
}

// The Host header is the caller's to choose; without PUBLIC_URL nothing
// may echo it, and there is no sitemap to point anywhere.
func TestNoPublicURLNeverUsesTheHost(t *testing.T) {
	get := serve(t, Config{})
	for _, path := range []string{"/robots.txt", "/chat-with-strangers"} {
		if body := get(path).Body.String(); strings.Contains(body, "drift.test") {
			t.Errorf("%s echoes the request host", path)
		}
	}
	if strings.Contains(get("/robots.txt").Body.String(), "Sitemap:") {
		t.Error("robots.txt names a sitemap that is not served")
	}
	if code := get("/sitemap.xml").Code; code != http.StatusNotFound {
		t.Errorf("sitemap without PUBLIC_URL = %d, want 404", code)
	}
	withURL := serve(t, Config{PublicURL: "https://drift.example"})("/anonymous-chat").Body.String()
	if !strings.Contains(withURL, `<link rel="canonical" href="https://drift.example/anonymous-chat">`) {
		t.Error("canonical link must use PUBLIC_URL")
	}
}

// Public pages ask Chrome to prerender the app on hover, and stay fresh
// for a returning visitor while refetched in the background.
func TestPagesPrerenderTheApp(t *testing.T) {
	get := serve(t, Config{})
	page := get("/chat-with-strangers")
	if cc := page.Header().Get("Cache-Control"); !strings.Contains(cc, "stale-while-revalidate") {
		t.Fatalf("Cache-Control = %q", cc)
	}
	if got := page.Header().Get("Speculation-Rules"); got != `"/speculation-rules.json"` {
		t.Fatalf("Speculation-Rules = %q", got)
	}
	rules := get("/speculation-rules.json")
	var parsed struct {
		Prerender []struct {
			Eagerness string `json:"eagerness"`
		} `json:"prerender"`
	}
	if ct := rules.Header().Get("Content-Type"); ct != "application/speculationrules+json" {
		t.Fatalf("rules Content-Type = %q", ct)
	}
	if err := json.Unmarshal(rules.Body.Bytes(), &parsed); err != nil || len(parsed.Prerender) != 1 || parsed.Prerender[0].Eagerness != "moderate" {
		t.Fatalf("rules = %s, %v", rules.Body, err)
	}
}
