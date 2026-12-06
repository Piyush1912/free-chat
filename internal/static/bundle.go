package static

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/evanw/esbuild/pkg/api"

	"github.com/v3danth/free-chat/internal/httpx"
)

// The client is about forty ES modules. Gzipped one by one they cost the
// browser 73 KB and forty requests; as one file they compress together.
// The project has no build step, so the server bundles them itself.
const (
	bundleEntry = "app.js"
	bundleMap   = "app.js.map"
	pageName    = "index.html"
)

// recheckEvery bounds how often a request stats the bundle's sources.
const recheckEvery = time.Second

// hashLen is how many hex digits of the bundle's SHA-256 go in its name.
// Forty bits make two builds sharing a name practically impossible.
const hashLen = 10

// appScriptTags are the ways index.html may load the bundle entry. The
// page is rewritten to load the hashed name instead, so the browser can
// keep the bundle a year and still fetch a new one after a deploy.
var appScriptTags = [][]byte{
	[]byte(`<script src="/app.js" type="module"></script>`),
	[]byte(`<script type="module" src="/app.js"></script>`),
}

// modulePreload matches one <link rel="modulepreload"> tag and its line.
// Each preload names a module that is inside the bundle, so keeping them
// would make the browser fetch every module anyway.
var modulePreload = regexp.MustCompile(`(?m)^[ \t]*<link\s+rel="modulepreload"[^>]*>[ \t]*\r?\n?`)

// release is one bundle under its content-hashed name. The name changes
// exactly when the bytes do, so it can be cached forever.
type release struct {
	path, mapPath  string // "/app.<hash>.js" and its ".map"; empty for none
	app, sourceMap httpx.Payload
	// chunks are the files code splitting puts apart, such as the staff
	// desk, which only staff load with import(). esbuild names each by its
	// content hash ("/chunk-<hash>.js"), so they too are cached forever.
	chunks map[string]httpx.Payload
}

// build is one bundled version of the client, served whole. It also keeps
// the release before it: a page that loaded the old index.html just
// before a rebuild still asks for the old name.
type build struct {
	page              httpx.Payload
	current, previous release
	inputs            []string // absolute paths the bundle was built from
	stamp             uint64   // sourcesStamp(inputs) when it was built
}

// bundler keeps the last good build and rebuilds it when a source changes.
type bundler struct {
	root      string // absolute
	recheck   time.Duration
	current   atomic.Pointer[build]
	checkedAt atomic.Int64 // unix nanoseconds of the last staleness check
	// rebuilding lets one request rebuild while the rest keep serving the
	// current build instead of waiting on esbuild.
	rebuilding sync.Mutex
	lastErr    string // guarded by rebuilding
}

func newBundler(root string) (*bundler, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve web root %s: %w", root, err)
	}
	b := &bundler{root: abs, recheck: recheckEvery}
	start := time.Now()
	first, err := b.build()
	if err != nil {
		return nil, err
	}
	b.current.Store(first)
	b.checkedAt.Store(time.Now().UnixNano())
	logBuild("web bundle built", first, time.Since(start))
	return b, nil
}

// latest returns the build to serve, rebuilding first when a source file
// changed. A failed rebuild is logged and the last good build kept, so an
// edit with a typo never takes the site down.
func (b *bundler) latest() *build {
	cur := b.current.Load()
	now := time.Now().UnixNano()
	if now-b.checkedAt.Load() < int64(b.recheck) || !b.rebuilding.TryLock() {
		return cur
	}
	defer b.rebuilding.Unlock()
	b.checkedAt.Store(now)
	cur = b.current.Load()
	if sourcesStamp(cur.inputs) == cur.stamp {
		return cur
	}
	start := time.Now()
	next, err := b.build()
	if err != nil {
		// Retry on every check, since the fix may be a new file the old
		// build never read, but log each distinct error once.
		if msg := err.Error(); msg != b.lastErr {
			b.lastErr = msg
			slog.Error("web bundle rebuild failed, serving the last good one", "err", err)
		}
		return cur
	}
	b.lastErr = ""
	next.previous = olderRelease(cur, next.current)
	b.current.Store(next)
	logBuild("web bundle rebuilt", next, time.Since(start))
	return next
}

// olderRelease is the release to keep servable next to current: the one
// cur served, unless the rebuild produced the same bytes (only index.html
// changed), in which case cur's own older release.
func olderRelease(cur *build, current release) release {
	if cur.current.path == current.path {
		return cur.previous
	}
	return cur.current
}

func logBuild(msg string, b *build, took time.Duration) {
	app := b.current.app
	slog.Info(msg, "path", b.current.path, "bytes", len(app.Body), "gzip", len(app.Gzip),
		"brotli", len(app.Brotli), "modules", len(b.inputs)-1, "took", took)
}

// build bundles app.js with everything it imports and prepares the page
// that loads it.
func (b *bundler) build() (*build, error) {
	result := api.Build(api.BuildOptions{
		AbsWorkingDir: b.root,
		EntryPoints:   []string{bundleEntry},
		Outdir:        b.root, // nothing is written; this only names the map
		Write:         false,
		Bundle:        true,
		// Splitting keeps an import() target out of app.js, so the desk
		// (staff only) is not in every visitor's download.
		Splitting:  true,
		EntryNames: "[name]",
		ChunkNames: "chunk-[hash]",
		Format:     api.FormatESModule,
		Platform:   api.PlatformBrowser,
		// The modules already use ES2021 syntax (??=, ||=). ES2022 leaves
		// that as written, and stops the minifier emitting anything newer
		// than the browsers that run the unbundled modules support.
		Target:            api.ES2022,
		MinifyWhitespace:  true,
		MinifyIdentifiers: true,
		MinifySyntax:      true,
		Charset:           api.CharsetUTF8,
		// External: the map's URL holds the bundle's hash, which is only
		// known after the build, so release adds the comment itself.
		Sourcemap: api.SourceMapExternal,
		Metafile:  true,
		LogLevel:  api.LogLevelSilent,
	})
	if len(result.Errors) > 0 {
		return nil, fmt.Errorf("bundle %s: %w", bundleEntry, esbuildError(result.Errors))
	}
	inputs, err := metafileInputs(b.root, result.Metafile)
	if err != nil {
		return nil, err
	}
	inputs = append(inputs, filepath.Join(b.root, pageName))
	var code, sourceMap []byte
	chunks := map[string]httpx.Payload{}
	for _, out := range result.OutputFiles {
		switch name := filepath.Base(out.Path); {
		case name == bundleEntry:
			code = out.Contents
		case name == bundleMap:
			sourceMap = out.Contents
		case strings.HasPrefix(name, "chunk-") && strings.HasSuffix(name, ".js"):
			// Chunk maps are left out: they are rare to need and the
			// chunk carries no comment pointing at one.
			chunks["/"+name] = httpx.NewBrotliPayload("text/javascript; charset=utf-8", out.Contents, httpx.BrotliBest)
		}
	}
	if code == nil {
		return nil, fmt.Errorf("bundle %s: esbuild wrote no %s", bundleEntry, bundleEntry)
	}
	rel := newRelease(code, sourceMap)
	rel.chunks = chunks
	page, err := os.ReadFile(filepath.Join(b.root, pageName))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", pageName, err)
	}
	startup, err := startupChunks(result.Metafile)
	if err != nil {
		return nil, err
	}
	page, err = withHashedScript(withChunkPreloads(withoutModulePreloads(page), startup), rel.path)
	if err != nil {
		return nil, fmt.Errorf("prepare %s: %w", pageName, err)
	}
	return &build{
		page:    httpx.NewBrotliPayload("text/html; charset=utf-8", page, httpx.BrotliBest),
		current: rel,
		inputs:  inputs,
		stamp:   sourcesStamp(inputs),
	}, nil
}

// newRelease names code by its hash and links it to its source map. The
// map is compressed at the fast quality: only developer tools fetch it,
// and at the best quality it alone took half a second to build.
func newRelease(code, sourceMap []byte) release {
	sum := sha256.Sum256(code)
	path := "/app." + hex.EncodeToString(sum[:])[:hashLen] + ".js"
	body := make([]byte, 0, len(code)+len(path)+32)
	body = append(body, code...)
	if !bytes.HasSuffix(body, []byte("\n")) {
		body = append(body, '\n')
	}
	body = append(body, "//# sourceMappingURL="...)
	body = append(body, path[1:]...) // relative, as esbuild writes it
	body = append(body, ".map\n"...)
	return release{
		path:      path,
		mapPath:   path + ".map",
		app:       httpx.NewBrotliPayload("text/javascript; charset=utf-8", body, httpx.BrotliBest),
		sourceMap: httpx.NewBrotliPayload("application/json", sourceMap, httpx.BrotliFast),
	}
}

func withoutModulePreloads(page []byte) []byte {
	return modulePreload.ReplaceAll(page, nil)
}

// withHashedScript points the page's script tag at the hashed bundle. It
// fails unless the page has exactly one known tag, so an edit to
// index.html cannot quietly leave the page loading the uncached name.
func withHashedScript(page []byte, path string) ([]byte, error) {
	var found []byte
	count := 0
	for _, tag := range appScriptTags {
		if n := bytes.Count(page, tag); n > 0 {
			count += n
			found = tag
		}
	}
	if count != 1 {
		return nil, fmt.Errorf("want one %s, found %d", appScriptTags[0], count)
	}
	return bytes.Replace(page, found, bytes.Replace(found, []byte("/"+bundleEntry), []byte(path), 1), 1), nil
}

// metafileInputs lists the files esbuild read, so a rebuild is checked
// against exactly the modules in the bundle and nothing else in web/.
// startupChunks lists the chunks app.js imports statically, as page paths
// ("/chunk-X.js"). The page preloads them, so the browser fetches them
// next to app.js instead of after it. Chunks loaded with import() (the
// desk) are left out: most visitors never need them.
func startupChunks(metafile string) ([]string, error) {
	var meta struct {
		Outputs map[string]struct {
			EntryPoint string `json:"entryPoint"`
			Imports    []struct {
				Path string `json:"path"`
				Kind string `json:"kind"`
			} `json:"imports"`
		} `json:"outputs"`
	}
	if err := json.Unmarshal([]byte(metafile), &meta); err != nil {
		return nil, fmt.Errorf("read esbuild metafile: %w", err)
	}
	var chunks []string
	for _, out := range meta.Outputs {
		if out.EntryPoint != bundleEntry {
			continue
		}
		for _, imp := range out.Imports {
			if imp.Kind == "import-statement" {
				chunks = append(chunks, "/"+filepath.Base(imp.Path))
			}
		}
	}
	slices.Sort(chunks)
	return chunks, nil
}

// withChunkPreloads adds a modulepreload link for each startup chunk just
// before the app's script tag.
func withChunkPreloads(page []byte, chunks []string) []byte {
	if len(chunks) == 0 {
		return page
	}
	var links bytes.Buffer
	for _, c := range chunks {
		links.WriteString(`<link rel="modulepreload" href="` + c + `">` + "\n")
	}
	for _, tag := range appScriptTags {
		if i := bytes.Index(page, tag); i >= 0 {
			return slices.Concat(page[:i], links.Bytes(), page[i:])
		}
	}
	return page
}

func metafileInputs(root, metafile string) ([]string, error) {
	var meta struct {
		Inputs map[string]json.RawMessage `json:"inputs"`
	}
	if err := json.Unmarshal([]byte(metafile), &meta); err != nil {
		return nil, fmt.Errorf("read esbuild metafile: %w", err)
	}
	inputs := make([]string, 0, len(meta.Inputs)+1)
	for name := range meta.Inputs {
		inputs = append(inputs, filepath.Join(root, filepath.FromSlash(name)))
	}
	slices.Sort(inputs) // sourcesStamp hashes them in order
	return inputs, nil
}

// sourcesStamp changes whenever any input is edited, removed or put back.
func sourcesStamp(files []string) uint64 {
	h := fnv.New64a()
	var buf [16]byte
	for _, file := range files {
		_, _ = io.WriteString(h, file) // hash writes never fail
		if info, err := os.Stat(file); err == nil {
			binary.LittleEndian.PutUint64(buf[:8], uint64(info.ModTime().UnixNano()))
			binary.LittleEndian.PutUint64(buf[8:], uint64(info.Size()))
			_, _ = h.Write(buf[:])
		}
	}
	return h.Sum64()
}

// esbuildError joins esbuild's messages as file:line:column: text.
func esbuildError(msgs []api.Message) error {
	lines := make([]string, 0, len(msgs))
	for _, m := range msgs {
		if m.Location == nil {
			lines = append(lines, m.Text)
			continue
		}
		lines = append(lines, fmt.Sprintf("%s:%d:%d: %s", m.Location.File, m.Location.Line, m.Location.Column, m.Text))
	}
	return errors.New(strings.Join(lines, "; "))
}
