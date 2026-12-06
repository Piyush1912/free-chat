// Package site serves Drift's public pages for people and search engines:
// landing pages for what people actually search for, the terms of use, the
// privacy policy, robots.txt and sitemap.xml. Pages are rendered once at
// startup from the tables in pages.go and legal.go.
//
// No page is generated per search query: thin pages made for searches are
// what Google calls doorway pages, and they can get a whole site removed.
package site

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/v3danth/free-chat/internal/httpx"
)

// Config fills the details only the operator knows. Empty fields show as
// "[to be added]" so a missing one is obvious before launch.
type Config struct {
	// PublicURL is https://example.com. The request's Host header is never
	// used: anyone can send any Host, and a cached page or sitemap would
	// then point search engines at their site. Empty gives relative
	// canonical links and no sitemap.
	PublicURL    string
	Operator     string // the person or company running Drift
	Contact      string // an email address for legal and privacy requests
	Jurisdiction string // whose law governs the terms
	Retention    time.Duration
}

// Page is one public page.
type Page struct {
	Path        string
	Nav         string // the short name in the footer links
	Title       string // the <title>, about 60 characters
	Description string // the meta description, about 155 characters
	H1, Lede    string
	Sections    []Section
	FAQ         []QA
	Updated     string // YYYY-MM-DD, for the sitemap and legal pages
	Legal       bool
}

type Section struct {
	H2    string
	Body  []string // paragraphs
	Items []string // a list after the paragraphs
}

type QA struct{ Q, A string }

//go:embed page.tmpl
var pageTemplate string

var tmpl = template.Must(template.New("page").Parse(pageTemplate))

// Routes serves every page in Pages() and robots.txt, and sitemap.xml
// when PublicURL is set. Everything is built once, here.
func Routes(mux *http.ServeMux, cfg Config) error {
	base := strings.TrimRight(cfg.PublicURL, "/")
	pages := filled(Pages(), cfg)
	for _, p := range pages {
		body, err := render(p, base+p.Path)
		if err != nil {
			return fmt.Errorf("render %s: %w", p.Path, err)
		}
		page := httpx.NewPayload("text/html; charset=utf-8", body)
		mux.HandleFunc("GET "+p.Path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", pageCache)
			w.Header()["Speculation-Rules"] = speculationHeader
			page.Serve(w, r)
		})
	}
	mux.HandleFunc("GET "+speculationPath, fixedFile("application/speculationrules+json", []byte(speculationRules)))
	mux.HandleFunc("GET /robots.txt", fixedFile("text/plain; charset=utf-8", []byte(Robots(base))))
	// A sitemap must list full URLs, so without a public URL there is none.
	if base == "" {
		return nil
	}
	mux.HandleFunc("GET /sitemap.xml", fixedFile("application/xml; charset=utf-8", []byte(Sitemap(base, pages))))
	return nil
}

// pageCache keeps a public page an hour, and a day more while it is
// fetched again in the background, so a returning visitor sees it at once
// (stale-while-revalidate: Chrome 75, Firefox 68).
const pageCache = "public, max-age=3600, stale-while-revalidate=86400"

// The public pages ask Chrome to prerender the app when someone holds the
// pointer on a link to it (eagerness moderate), so its modules are loaded
// before the click. A header, not an inline script, so the content
// security policy stays strict. Browsers without Speculation Rules
// (Firefox, Safari) ignore it. web/app.js waits for the page to be shown
// before it boots.
const (
	speculationPath  = "/speculation-rules.json"
	speculationRules = `{"prerender":[{"source":"document","where":{"href_matches":"/"},"eagerness":"moderate"}]}`
)

var speculationHeader = []string{`"` + speculationPath + `"`}

// fixedFile serves body, built once at start, and lets caches keep it an
// hour: robots.txt and the sitemap change only with a deploy.
func fixedFile(contentType string, body []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "public, max-age=3600")
		_, _ = w.Write(body)
	}
}

// filled puts the operator's details into the legal text.
func filled(pages []Page, cfg Config) []Page {
	or := func(s string) string {
		if s == "" {
			return "[to be added]"
		}
		return s
	}
	days := int(cfg.Retention / (24 * time.Hour))
	retention := strconv.Itoa(days) + " days"
	if days == 1 {
		retention = "1 day"
	}
	rep := strings.NewReplacer("{operator}", or(cfg.Operator), "{contact}", or(cfg.Contact),
		"{jurisdiction}", or(cfg.Jurisdiction), "{retention}", retention)
	out := make([]Page, len(pages))
	for i, p := range pages {
		p.Lede = rep.Replace(p.Lede)
		secs := make([]Section, len(p.Sections))
		for j, s := range p.Sections {
			s.Body = replaceAll(rep, s.Body)
			s.Items = replaceAll(rep, s.Items)
			secs[j] = s
		}
		p.Sections = secs
		out[i] = p
	}
	return out
}

func replaceAll(rep *strings.Replacer, in []string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = rep.Replace(s)
	}
	return out
}

// render builds a page whose canonical link is canonical: a full URL, or
// the bare path when there is no public URL.
func render(p Page, canonical string) ([]byte, error) {
	ld, err := structuredData(p)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	err = tmpl.Execute(&b, struct {
		Page
		Canonical string
		JSONLD    template.JS
		Landing   []Page
	}{p, canonical, template.JS(ld), landingPages()})
	return b.Bytes(), err
}

// structuredData describes the page for search engines (schema.org).
func structuredData(p Page) (string, error) {
	graph := []any{map[string]any{"@type": "WebPage", "name": p.Title, "description": p.Description}}
	if len(p.FAQ) > 0 {
		qs := make([]any, len(p.FAQ))
		for i, qa := range p.FAQ {
			qs[i] = map[string]any{"@type": "Question", "name": qa.Q,
				"acceptedAnswer": map[string]any{"@type": "Answer", "text": qa.A}}
		}
		graph = append(graph, map[string]any{"@type": "FAQPage", "mainEntity": qs})
	}
	b, err := json.Marshal(map[string]any{"@context": "https://schema.org", "@graph": graph})
	return string(b), err
}

func landingPages() []Page {
	var out []Page
	for _, p := range Pages() {
		if !p.Legal {
			out = append(out, p)
		}
	}
	return out
}

// Robots keeps crawlers on the public pages: the API, images, faces, the
// socket and the health check are not content, and there are millions of
// face URLs. Crawl spent on them is crawl not spent on the pages that
// rank. The sitemap line needs a full URL, so it is left out when base is
// empty.
func Robots(base string) string {
	rules := "User-agent: *\nAllow: /\nDisallow: /auth/\nDisallow: /media/\nDisallow: /avatar/\nDisallow: /admin\nDisallow: /me\nDisallow: /ws\nDisallow: /healthz\n"
	if base == "" {
		return rules
	}
	return rules + "\nSitemap: " + base + "/sitemap.xml\n"
}

// Sitemap lists the home page and every page in pages. The home page has
// no date of its own, so it takes the newest page's: a lastmod that moves
// only when something changed is one search engines keep trusting.
func Sitemap(base string, pages []Page) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n" + `<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")
	url := func(path, updated string) {
		b.WriteString("  <url><loc>" + template.HTMLEscapeString(base+path) + "</loc>")
		if updated != "" {
			b.WriteString("<lastmod>" + updated + "</lastmod>")
		}
		b.WriteString("</url>\n")
	}
	url("/", newestUpdate(pages))
	for _, p := range pages {
		url(p.Path, p.Updated)
	}
	url("/faces", "")
	b.WriteString("</urlset>\n")
	return b.String()
}

// newestUpdate is the latest Updated date in pages. Dates are YYYY-MM-DD,
// so the largest string is the newest.
func newestUpdate(pages []Page) string {
	newest := ""
	for _, p := range pages {
		newest = max(newest, p.Updated)
	}
	return newest
}
