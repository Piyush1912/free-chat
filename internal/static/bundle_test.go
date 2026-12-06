package static

import (
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// writeFiles writes each name -> body under root, creating directories.
func writeFiles(t testing.TB, root string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		file := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// touchLater moves a file's modification time forward, so a rewrite in
// the same clock tick still counts as a change.
func touchLater(t *testing.T, file string) {
	t.Helper()
	later := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(file, later, later); err != nil {
		t.Fatal(err)
	}
}

const modulePage = `<!doctype html>
<head>
<link rel="stylesheet" href="/style.css">
<link rel="modulepreload" href="/state.js">
<link rel="modulepreload" href="/room/feed.js">
</head>
<body>
<script src="/app.js" type="module"></script>
</body>
`

func newModuleSite(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"index.html":    modulePage,
		"app.js":        "import { feedLine } from './room/feed.js';\nimport { createProofs } from './pow.js';\ndocument.body.append(feedLine(), String(createProofs()));\n",
		"room/feed.js":  "import { greeting } from '../state.js';\nexport function feedLine() { return greeting + ' from the nested feed'; }\n",
		"state.js":      "export const greeting = 'hello';\n",
		"pow.js":        "export function createProofs(workerURL = '/pow-worker.js') { return new Worker(workerURL); }\n",
		"pow-worker.js": "self.onmessage = () => postMessage('worker body');\n",
	})
	return root
}

func newBundledSite(t *testing.T) (string, *Server) {
	t.Helper()
	root := newModuleSite(t)
	s, err := NewBundled(root)
	if err != nil {
		t.Fatal(err)
	}
	s.bundle.recheck = 0
	return root, s
}

func TestBundleHoldsNestedModulesButNotTheWorker(t *testing.T) {
	_, s := newBundledSite(t)
	rec := get(s, "/app.js", nil)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, "from the nested feed") || !strings.Contains(body, "hello") {
		t.Fatalf("bundle misses nested modules: %d %q", rec.Code, body)
	}
	if strings.Contains(body, "import ") || strings.Contains(body, "worker body") {
		t.Fatalf("bundle still imports, or inlined the worker: %q", body)
	}
	mapURL := "/app." + hashOf(t, s) + ".js.map"
	if !strings.HasSuffix(body, "\n//# sourceMappingURL="+mapURL[1:]+"\n") {
		t.Fatalf("bundle does not link %s: %q", mapURL, body)
	}
	if rec := get(s, mapURL, nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "room/feed.js") {
		t.Fatalf("linked source map: %d %q", rec.Code, rec.Body.String())
	}
	if !strings.Contains(body, `"/pow-worker.js"`) {
		t.Fatalf("worker URL lost: %q", body)
	}
	if rec.Header().Get("ETag") == "" || !strings.Contains(rec.Header().Get("Content-Type"), "javascript") {
		t.Fatalf("headers: %v", rec.Header())
	}
	if rec := get(s, "/pow-worker.js", nil); rec.Body.String() != "self.onmessage = () => postMessage('worker body');\n" {
		t.Fatalf("worker not served from disk: %q", rec.Body.String())
	}
	if rec := get(s, "/app.js.map", nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "room/feed.js") {
		t.Fatalf("source map: %d %q", rec.Code, rec.Body.String())
	}
}

func TestBundledPageDropsModulePreloads(t *testing.T) {
	_, s := newBundledSite(t)
	for _, target := range []string{"/", "/index.html"} {
		page := get(s, target, nil).Body.String()
		if strings.Contains(page, "modulepreload") {
			t.Fatalf("%s still preloads modules: %q", target, page)
		}
		if !strings.Contains(page, `<script src="/app.`+hashOf(t, s)+`.js" type="module"></script>`) || !strings.Contains(page, `href="/style.css"`) {
			t.Fatalf("%s lost the rest of the page: %q", target, page)
		}
	}
}

// hashOf returns the hash in the bundle name the served page loads.
func hashOf(t *testing.T, s *Server) string {
	t.Helper()
	m := regexp.MustCompile(`<script src="/app\.([0-9a-f]{10})\.js" type="module">`).FindStringSubmatch(get(s, "/", nil).Body.String())
	if m == nil {
		t.Fatalf("page loads no hashed bundle: %q", get(s, "/", nil).Body.String())
	}
	return m[1]
}

func TestHashedBundleIsCachedForeverAndPageRevalidates(t *testing.T) {
	_, s := newBundledSite(t)
	name := "/app." + hashOf(t, s) + ".js"
	hashed := get(s, name, map[string]string{"Accept-Encoding": "br"})
	if hashed.Code != http.StatusOK || hashed.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" {
		t.Fatalf("%s: %d %q", name, hashed.Code, hashed.Header().Get("Cache-Control"))
	}
	if cc := get(s, name+".map", nil).Header().Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
		t.Fatalf("hashed map: %q", cc)
	}
	for _, target := range []string{"/", "/index.html", "/app.js", "/app.js.map"} {
		if cc := get(s, target, nil).Header().Get("Cache-Control"); cc != "no-cache" {
			t.Fatalf("%s must revalidate, got %q", target, cc)
		}
	}
	// Pages opened before the hashed name existed still load /app.js.
	if plain, h := get(s, "/app.js", nil).Body.String(), get(s, name, nil).Body.String(); plain != h {
		t.Fatalf("/app.js differs from %s", name)
	}
	if rec := get(s, "/app.0123456789.js", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown hash: %d", rec.Code)
	}
}

func TestRebuildRenamesBundleAndKeepsThePreviousOne(t *testing.T) {
	root, s := newBundledSite(t)
	edit := func(greeting string) string {
		writeFiles(t, root, map[string]string{"state.js": "export const greeting = '" + greeting + "';\n"})
		touchLater(t, filepath.Join(root, "state.js"))
		get(s, "/app.js", nil) // triggers the rebuild
		return "/app." + hashOf(t, s) + ".js"
	}
	first := "/app." + hashOf(t, s) + ".js"
	second := edit("goodbye")
	if second == first || !strings.Contains(get(s, second, nil).Body.String(), "goodbye") {
		t.Fatalf("rebuild kept the name %s", first)
	}
	if rec := get(s, first, nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "hello") ||
		rec.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" {
		t.Fatalf("previous bundle not kept: %d", rec.Code)
	}
	if rec := get(s, first+".map", nil); rec.Code != http.StatusOK {
		t.Fatalf("previous map not kept: %d", rec.Code)
	}
	// A page-only edit keeps the bundle name and the previous one.
	writeFiles(t, root, map[string]string{"index.html": strings.Replace(modulePage, "<head>", "<head><title>Drift</title>", 1)})
	touchLater(t, filepath.Join(root, "index.html"))
	if page := get(s, "/", nil).Body.String(); !strings.Contains(page, "<title>Drift</title>") || hashOf(t, s) != second[5:15] {
		t.Fatalf("page edit: %q", page)
	}
	if rec := get(s, first, nil); rec.Code != http.StatusOK {
		t.Fatalf("page edit dropped the previous bundle: %d", rec.Code)
	}
	third := edit("again")
	if rec := get(s, second, nil); rec.Code != http.StatusOK {
		t.Fatalf("previous bundle not kept: %d", rec.Code)
	}
	if rec := get(s, first, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("two builds back must be gone, got %d", rec.Code)
	}
	if third == second {
		t.Fatal("third rebuild kept the name")
	}
}

func TestNewBundledNeedsExactlyOneScriptTag(t *testing.T) {
	for name, page := range map[string]string{
		"missing":     strings.Replace(modulePage, `<script src="/app.js" type="module"></script>`, `<script src="/main.js" type="module"></script>`, 1),
		"twice":       strings.Replace(modulePage, "</body>", `<script type="module" src="/app.js"></script></body>`, 1),
		"other order": strings.Replace(modulePage, `<script src="/app.js" type="module">`, `<script type="module" src="/app.js">`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			root := newModuleSite(t)
			writeFiles(t, root, map[string]string{"index.html": page})
			_, err := NewBundled(root)
			if (name == "other order") != (err == nil) {
				t.Fatalf("NewBundled: %v", err)
			}
		})
	}
}

func TestBundleRebuildsWhenAModuleChanges(t *testing.T) {
	root, s := newBundledSite(t)
	before := get(s, "/app.js", nil).Header().Get("ETag")
	file := filepath.Join(root, "state.js")
	writeFiles(t, root, map[string]string{"state.js": "export const greeting = 'goodbye';\n"})
	touchLater(t, file)
	rec := get(s, "/app.js", nil)
	if rec.Header().Get("ETag") == before || !strings.Contains(rec.Body.String(), "goodbye") {
		t.Fatalf("stale bundle served: %q", rec.Body.String())
	}
}

func TestBundleKeepsLastGoodBuildOnABrokenEdit(t *testing.T) {
	root, s := newBundledSite(t)
	good := get(s, "/app.js", nil).Body.String()
	writeFiles(t, root, map[string]string{"state.js": "export const greeting = ;\n"})
	touchLater(t, filepath.Join(root, "state.js"))
	if got := get(s, "/app.js", nil).Body.String(); got != good {
		t.Fatalf("broken edit replaced the good bundle: %q", got)
	}
	writeFiles(t, root, map[string]string{"state.js": "export const greeting = 'fixed';\n"})
	touchLater(t, filepath.Join(root, "state.js"))
	if got := get(s, "/app.js", nil).Body.String(); !strings.Contains(got, "fixed") {
		t.Fatalf("fix not picked up: %q", got)
	}
}

func TestBundleRechecksAtMostOncePerInterval(t *testing.T) {
	root, s := newBundledSite(t)
	s.bundle.recheck = time.Hour
	before := get(s, "/app.js", nil).Body.String()
	writeFiles(t, root, map[string]string{"state.js": "export const greeting = 'soon';\n"})
	touchLater(t, filepath.Join(root, "state.js"))
	if got := get(s, "/app.js", nil).Body.String(); got != before {
		t.Fatalf("rebuilt inside the interval: %q", got)
	}
}

func TestNewBundledFailsOnASyntaxError(t *testing.T) {
	root := newModuleSite(t)
	writeFiles(t, root, map[string]string{"room/feed.js": "export function feedLine( {\n"})
	_, err := NewBundled(root)
	if err == nil || !strings.Contains(err.Error(), "room/feed.js") {
		t.Fatalf("want an error naming room/feed.js, got %v", err)
	}
}

func TestDevModeServesModulesAsWritten(t *testing.T) {
	root := newModuleSite(t)
	s := New(root)
	if got := get(s, "/", nil).Body.String(); got != modulePage {
		t.Fatalf("dev page changed: %q", got)
	}
	app, _ := os.ReadFile(filepath.Join(root, "app.js"))
	if got := get(s, "/app.js", nil).Body.String(); got != string(app) {
		t.Fatalf("dev app.js changed: %q", got)
	}
	if rec := get(s, "/app.js.map", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("dev serves a source map: %d", rec.Code)
	}
}

// BenchmarkServeAppJS compares serving /app.js module by module with the
// bundle. Bundle mode adds a clock read per request and stats its sources
// at most once per recheck interval.
func BenchmarkServeAppJS(b *testing.B) {
	root := b.TempDir()
	writeFiles(b, root, map[string]string{
		"index.html": modulePage,
		"app.js":     "import { greeting } from './state.js';\ndocument.title = greeting;\n",
		"state.js":   "export const greeting = 'hello';\n",
	})
	bundled, err := NewBundled(root)
	if err != nil {
		b.Fatal(err)
	}
	hashed := bundled.bundle.latest().current.path
	for _, tc := range []struct {
		name, target, encoding string
		s                      *Server
	}{
		{"dev", "/app.js", "gzip", New(root)},
		{"bundled", "/app.js", "gzip", bundled},
		{"bundled-hashed-gzip", hashed, "gzip", bundled},
		{"bundled-hashed-br", hashed, "gzip, deflate, br, zstd", bundled},
	} {
		header := map[string]string{"Accept-Encoding": tc.encoding}
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				get(tc.s, tc.target, header)
			}
		})
	}
}

// A module only loaded with import() (the staff desk) must stay out of
// app.js and be served as its own content-hashed chunk, kept forever.
func TestLazyImportIsSplitIntoACachedChunk(t *testing.T) {
	root := newModuleSite(t)
	writeFiles(t, root, map[string]string{
		"app.js":       "import { greeting } from './state.js';\ndocument.body.append(greeting);\nexport const openDesk = () => import('./desk/desk.js');\n",
		"desk/desk.js": "export const deskText = 'only for staff desk';\n",
	})
	s, err := NewBundled(root)
	if err != nil {
		t.Fatal(err)
	}
	app := get(s, "/app.js", nil).Body.String()
	if strings.Contains(app, "only for staff desk") {
		t.Fatalf("the lazy module was put in app.js: %q", app)
	}
	chunk := regexp.MustCompile(`chunk-[A-Z0-9]+\.js`).FindString(app)
	if chunk == "" {
		t.Fatalf("app.js names no chunk: %q", app)
	}
	rec := get(s, "/"+chunk, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "only for staff desk") {
		t.Fatalf("chunk %s: %d %q", chunk, rec.Code, rec.Body.String())
	}
	if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Fatalf("chunk Cache-Control = %q, want cached forever", cc)
	}
	if page := get(s, "/", nil).Body.String(); strings.Contains(page, chunk) {
		t.Fatalf("the page preloads the lazy chunk %s: %q", chunk, page)
	}
}

// Code shared by app.js and a lazy module lands in a chunk app.js needs at
// startup; the page preloads it so it does not wait for app.js first.
func TestPagePreloadsSharedStartupChunk(t *testing.T) {
	root := newModuleSite(t)
	writeFiles(t, root, map[string]string{
		"app.js":       "import { greeting } from './state.js';\ndocument.body.append(greeting);\nexport const openDesk = () => import('./desk/desk.js');\n",
		"desk/desk.js": "import { greeting } from '../state.js';\nexport const deskText = greeting + ' desk';\n",
	})
	s, err := NewBundled(root)
	if err != nil {
		t.Fatal(err)
	}
	app := get(s, "/app.js", nil).Body.String()
	shared := regexp.MustCompile(`from\s*"\./(chunk-[A-Z0-9]+\.js)"`).FindStringSubmatch(app)
	if shared == nil {
		t.Fatalf("app.js imports no shared chunk: %q", app)
	}
	page := get(s, "/", nil).Body.String()
	if !strings.Contains(page, `<link rel="modulepreload" href="/`+shared[1]+`">`) {
		t.Fatalf("page does not preload %s: %q", shared[1], page)
	}
}
