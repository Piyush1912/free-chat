// Package clienterrors counts the JavaScript errors browsers report, so a
// bug that breaks the page for some people shows on the control panel
// before anyone writes in. It keeps only what the code says (the error
// and where it was thrown), counted by kind, in memory: no names, no
// message text, no IPs, and a restart starts over.
package clienterrors

import (
	"cmp"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/v3danth/free-chat/internal/apperr"
	"github.com/v3danth/free-chat/internal/httpx"
	"github.com/v3danth/free-chat/internal/ratelimit"
)

const (
	// maxKinds caps how many different errors are kept, so a flood of
	// made-up ones cannot grow memory without end. New kinds past it are
	// counted together as "other".
	maxKinds = 300
	// maxText is how much of an error message and its source are kept.
	maxText = 160
)

var errTooMany = apperr.New(apperr.RateLimited, "too many error reports")

// Count is one kind of error and how often it was reported.
type Count struct {
	Message string    `json:"message"`
	Source  string    `json:"source"`
	Count   int       `json:"count"`
	Last    time.Time `json:"last"`
}

// Counter holds the counts.
type Counter struct {
	mu    sync.Mutex
	kinds map[string]*Count
	total uint64
	other int
}

func NewCounter() *Counter { return &Counter{kinds: make(map[string]*Count)} }

// Add counts one report. message and source are cleaned first.
func (c *Counter) Add(message, source string, now time.Time) {
	message, source = clean(message), cleanSource(source)
	if message == "" {
		return
	}
	key := message + "\x00" + source
	c.mu.Lock()
	defer c.mu.Unlock()
	c.total++
	k, ok := c.kinds[key]
	if !ok {
		if len(c.kinds) >= maxKinds {
			c.other++
			return
		}
		k = &Count{Message: message, Source: source}
		c.kinds[key] = k
	}
	k.Count++
	k.Last = now
}

// Top is the n most reported kinds, most first.
func (c *Counter) Top(n int) []Count {
	c.mu.Lock()
	list := make([]Count, 0, len(c.kinds)+1)
	for _, k := range c.kinds {
		list = append(list, *k)
	}
	if c.other > 0 {
		list = append(list, Count{Message: "other errors (too many kinds to list)", Count: c.other})
	}
	c.mu.Unlock()
	slices.SortFunc(list, func(a, b Count) int { return cmp.Compare(b.Count, a.Count) })
	return list[:min(n, len(list))]
}

// Total is every report since the server started.
func (c *Counter) Total() uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.total
}

// clean keeps one line of at most maxText characters.
func clean(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	if utf8.RuneCountInString(s) > maxText {
		s = string([]rune(s)[:maxText])
	}
	return strings.ToValidUTF8(s, "")
}

// cleanSource keeps a script's path and line, never its query string or
// another site's address (a browser extension's error is not ours).
func cleanSource(s string) string {
	file, at, _ := strings.Cut(clean(s), " ")
	u, err := url.Parse(file)
	if err != nil || (u.Host != "" && u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	return strings.TrimSpace(u.Path + " " + at)
}

// Routes:
//
//	POST /client-errors  anyone; {"message", "source"} -> 204
//
// No login: a page can break before anyone signs in. keyOf turns the
// caller into a rate-limit key (a hash of the IP); each key may send 20
// reports in 10 minutes.
func Routes(mux *http.ServeMux, c *Counter, keyOf func(*http.Request) uint64) {
	limit := ratelimit.New(ratelimit.Config{Rate: 20, Window: 10 * time.Minute})
	mux.HandleFunc("POST /client-errors", func(w http.ResponseWriter, r *http.Request) {
		if !limit.Allow(keyOf(r)) {
			httpx.Error(w, errTooMany)
			return
		}
		req, err := httpx.DecodeJSON[struct {
			Message string `json:"message"`
			Source  string `json:"source"`
		}](w, r)
		if err == nil {
			c.Add(req.Message, req.Source, time.Now())
		}
		httpx.NoContent(w, err)
	})
}
