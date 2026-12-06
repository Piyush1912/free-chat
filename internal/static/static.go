// Package static serves the web client. Each file is read, compressed and
// hashed once per version, not once per request: app.js and the flags are
// text that Brotli and gzip make four to six times smaller, and serving
// from memory skips a disk read per request. A file edited on disk is
// picked up by its modification time, so a running server never serves
// stale code. On a live site (NewBundled) a file is looked at on disk at
// most once a second, so a busy page costs no disk call per request.
package static

import (
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/v3danth/free-chat/internal/httpx"
)

// Go's own table has no type for the web manifest, and a host's
// /etc/mime.types may or may not, so it is registered here.
func init() { _ = mime.AddExtensionType(".webmanifest", "application/manifest+json") }

// maxCached bounds what is held in memory; larger files stream from disk.
const maxCached = 2 << 20

// Cache-Control values. Files whose names change with their content (the
// flags, the hashed bundle) are kept a year without asking again.
// Everything else revalidates: those names carry no version, and an old
// app.js next to a new server breaks the protocol.
const (
	cacheForever = "public, max-age=31536000, immutable"
	revalidate   = "no-cache"
)

// immutablePrefixes never change once shipped.
var immutablePrefixes = []string{"/flags/"}

// bestQualityUpTo is the largest file compressed at Brotli's best quality.
// Files load on their first request, and the best quality takes about
// 120 ms for a 90 KB flag but over 300 ms for the 180 KB one.
const bestQualityUpTo = 128 << 10

// maxMissing bounds the names remembered as not found, so random paths
// cannot grow the map without limit; it is emptied when full.
const maxMissing = 4096

type asset struct {
	mod          time.Time
	size         int64
	cacheControl string
	checkedAt    atomic.Int64 // Unix nanoseconds of the last look at the file on disk
	httpx.Payload
}

type Server struct {
	root    string
	recheck time.Duration // how long a look at the disk stays good; 0 looks every time
	mu      sync.RWMutex
	cache   map[string]*asset // by the path asked for, so "/" finds index.html
	missing map[string]int64  // path -> Unix nanoseconds it was found missing
	bundle  *bundler          // nil serves each module from disk
}

// New serves root as it is on disk, one module per request: what
// development wants, since an edit shows on the next reload.
func New(root string) *Server {
	return &Server{root: root, cache: map[string]*asset{}, missing: map[string]int64{}}
}

// NewBundled serves root with app.js and every module it imports as one
// minified file named by its hash, and index.html without its
// modulepreload links and pointing at that name. It fails when the
// modules do not build, so a broken client never goes live.
func NewBundled(root string) (*Server, error) {
	b, err := newBundler(root)
	if err != nil {
		return nil, err
	}
	s := New(root)
	s.bundle = b
	s.recheck = recheckEvery
	return s, nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name := path.Clean("/" + r.URL.Path)
	if p, cc, ok := s.bundled(name); ok {
		w.Header().Set("Cache-Control", cc)
		p.Serve(w, r)
		return
	}
	now := time.Now().UnixNano()
	if a := s.fresh(name, now); a != nil {
		serveAsset(w, r, a)
		return
	}
	if s.isKnownMissing(name, now) {
		http.NotFound(w, r)
		return
	}
	file, info, ok := s.resolve(name)
	if !ok {
		s.noteMissing(name, now)
		http.NotFound(w, r)
		return
	}
	if info.Size() > maxCached {
		w.Header().Set("Cache-Control", cacheControl(name))
		http.ServeFile(w, r, file)
		return
	}
	a, err := s.load(name, file, info, now)
	if err != nil {
		http.Error(w, "could not read file", http.StatusInternalServerError)
		return
	}
	serveAsset(w, r, a)
}

func serveAsset(w http.ResponseWriter, r *http.Request, a *asset) {
	w.Header().Set("Cache-Control", a.cacheControl)
	w.Header().Set("Last-Modified", a.mod.UTC().Format(http.TimeFormat))
	a.Serve(w, r)
}

// resolve finds the file on disk for name, the folder's index.html for a
// folder.
func (s *Server) resolve(name string) (string, fs.FileInfo, bool) {
	file := filepath.Join(s.root, filepath.FromSlash(name))
	info, err := os.Stat(file)
	if err == nil && info.IsDir() {
		file = filepath.Join(file, "index.html")
		info, err = os.Stat(file)
	}
	if err != nil || !info.Mode().IsRegular() {
		return "", nil, false
	}
	return file, info, true
}

// fresh is the cached asset for name when its last look at the disk is
// recent enough to trust without another.
func (s *Server) fresh(name string, now int64) *asset {
	if s.recheck == 0 {
		return nil
	}
	s.mu.RLock()
	a := s.cache[name]
	s.mu.RUnlock()
	if a == nil || now-a.checkedAt.Load() >= int64(s.recheck) {
		return nil
	}
	return a
}

// isKnownMissing: name was not on disk at a recent look, so crawlers and
// scanners asking for made-up paths cost no disk call each.
func (s *Server) isKnownMissing(name string, now int64) bool {
	if s.recheck == 0 {
		return false
	}
	s.mu.RLock()
	at, ok := s.missing[name]
	s.mu.RUnlock()
	return ok && now-at < int64(s.recheck)
}

func (s *Server) noteMissing(name string, now int64) {
	if s.recheck == 0 {
		return
	}
	s.mu.Lock()
	if len(s.missing) >= maxMissing {
		clear(s.missing)
	}
	s.missing[name] = now
	s.mu.Unlock()
}

// bundled returns the in-memory build of name in bundle mode, with its
// Cache-Control. The plain /app.js stays for pages opened before the
// hashed name existed; it revalidates, since its bytes change.
func (s *Server) bundled(name string) (httpx.Payload, string, bool) {
	if s.bundle == nil {
		return httpx.Payload{}, "", false
	}
	b := s.bundle.latest()
	switch name {
	case "/", "/" + pageName:
		return b.page, revalidate, true
	case "/" + bundleEntry:
		return b.current.app, revalidate, true
	case "/" + bundleMap:
		return b.current.sourceMap, revalidate, true
	}
	for _, rel := range [...]release{b.current, b.previous} {
		switch {
		case rel.path == "":
		case name == rel.path:
			return rel.app, cacheForever, true
		case name == rel.mapPath:
			return rel.sourceMap, cacheForever, true
		}
		if chunk, ok := rel.chunks[name]; ok {
			return chunk, cacheForever, true
		}
	}
	return httpx.Payload{}, "", false
}

func cacheControl(name string) string {
	for _, p := range immutablePrefixes {
		if strings.HasPrefix(name, p) {
			return cacheForever
		}
	}
	return revalidate
}

// brotliQuality spends the best quality where it stays quick.
func brotliQuality(size int) int {
	if size <= bestQualityUpTo {
		return httpx.BrotliBest
	}
	return httpx.BrotliFast
}

// load returns the cached asset for name, rebuilding it when the file on
// disk changed since it was cached.
func (s *Server) load(name, file string, info fs.FileInfo, now int64) (*asset, error) {
	s.mu.RLock()
	a := s.cache[name]
	s.mu.RUnlock()
	if a != nil && a.mod.Equal(info.ModTime()) && a.size == info.Size() {
		a.checkedAt.Store(now)
		return a, nil
	}
	body, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	ctype := mime.TypeByExtension(path.Ext(file))
	if ctype == "" {
		ctype = http.DetectContentType(body)
	}
	a = &asset{mod: info.ModTime(), size: info.Size(), cacheControl: cacheControl(name), Payload: httpx.NewBrotliPayload(ctype, body, brotliQuality(len(body)))}
	a.checkedAt.Store(now)
	s.mu.Lock()
	s.cache[name] = a
	delete(s.missing, name)
	s.mu.Unlock()
	return a, nil
}
