package anonymizer

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"
)

// Source is one public list. Exempt lists win over blocked ones.
type Source struct {
	Name   string
	URL    string
	Exempt bool
}

// Sources are the lists Drift uses. iCloud Private Relay is exempt: it
// hides an iPhone user's IP by default, and blocking it would turn away
// ordinary people rather than people hiding from a ban.
var Sources = []Source{
	{Name: "tor", URL: "https://check.torproject.org/torbulkexitlist"},
	{Name: "vpn", URL: "https://raw.githubusercontent.com/X4BNet/lists_vpn/main/output/vpn/ipv4.txt"}, // MIT
	{Name: "datacenter", URL: "https://raw.githubusercontent.com/X4BNet/lists_vpn/main/output/datacenter/ipv4.txt"},
	{Name: "private-relay", URL: "https://mask-api.icloud.com/egress-ip-ranges.csv", Exempt: true},
}

// maxListBytes caps one download; Apple's list, the largest, is ~12 MB.
const maxListBytes = 64 << 20

type lists struct{ blocked, exempt []Ranges }

// Guard answers IsAnonymous from the lists loaded last. It is safe for
// concurrent use; Load swaps the lists atomically.
type Guard struct {
	dir     string
	sources []Source
	cur     atomic.Pointer[lists]
}

// NewGuard keeps its lists as files in dir, one per source.
func NewGuard(dir string, sources []Source) *Guard {
	g := &Guard{dir: dir, sources: sources}
	g.cur.Store(&lists{})
	return g
}

// IsAnonymous reports whether ip is on a blocked list and on no exempt
// one. Loopback and private addresses never are, so local development and
// a reverse proxy on the same network are unaffected. An unparsable ip is
// not anonymous: the caller already decided it is the client's address.
func (g *Guard) IsAnonymous(ip string) bool {
	a, err := netip.ParseAddr(ip)
	if err != nil || a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() || a.IsUnspecified() {
		return false
	}
	l := g.cur.Load()
	for _, r := range l.exempt {
		if r.Contains(a) {
			return false
		}
	}
	for _, r := range l.blocked {
		if r.Contains(a) {
			return true
		}
	}
	return false
}

// Load reads every list file present in dir. A missing file leaves that
// list empty; a guard with no lists blocks nothing.
func (g *Guard) Load() error {
	next := &lists{}
	var loaded []any
	for _, s := range g.sources {
		raw, err := os.ReadFile(g.path(s))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("open %s list: %w", s.Name, err)
		}
		r, err := ParseRanges(bytes.NewReader(raw))
		if err != nil {
			return fmt.Errorf("read %s list: %w", s.Name, err)
		}
		if s.Exempt {
			next.exempt = append(next.exempt, r)
		} else {
			next.blocked = append(next.blocked, r)
		}
		loaded = append(loaded, s.Name, r.Len())
	}
	g.cur.Store(next)
	slog.Info("anonymizer lists loaded", loaded...)
	return nil
}

func (g *Guard) path(s Source) string { return filepath.Join(g.dir, s.Name+".txt") }

// Refresh downloads every list, keeping the old file when a download
// fails, then loads what is on disk.
func (g *Guard) Refresh(ctx context.Context, client *http.Client) error {
	if err := os.MkdirAll(g.dir, 0o755); err != nil {
		return err
	}
	var errs []error
	for _, s := range g.sources {
		if err := download(ctx, client, s.URL, g.path(s)); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", s.Name, err))
		}
	}
	if err := g.Load(); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// Run refreshes the lists now and then every interval until ctx ends.
// Failures are logged and retried at the next tick; the old lists stay.
func (g *Guard) Run(ctx context.Context, client *http.Client, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		if err := g.Refresh(ctx, client); err != nil {
			slog.Warn("anonymizer refresh failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// download writes url to path through a temporary file, so a reader never
// sees half a list.
func download(ctx context.Context, client *http.Client, url, path string) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: %s", url, res.Status)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".list-*")
	if err != nil {
		return err
	}
	// After the rename there is nothing left to remove; the error is moot.
	defer func() { _ = os.Remove(tmp.Name()) }()
	n, err := io.Copy(tmp, io.LimitReader(res.Body, maxListBytes+1))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	switch {
	case err != nil:
		return err
	case n > maxListBytes:
		return fmt.Errorf("GET %s: larger than %d bytes", url, maxListBytes)
	case n == 0:
		return fmt.Errorf("GET %s: empty", url)
	}
	return os.Rename(tmp.Name(), path)
}
