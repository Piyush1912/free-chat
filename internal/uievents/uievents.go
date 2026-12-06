// Package uievents counts what people tap on the page, by event name only,
// so the team can see which ways in and which buttons get used (which
// entry tab people pick, how many open a sheet and then send). Nothing
// says who: no user id, no IP, no cookie, nothing typed. Counts live in
// memory for the last 24 hours, one bucket per hour.
package uievents

import (
	"maps"
	"net/http"
	"sync"
	"time"

	"github.com/v3danth/free-chat/internal/apperr"
	"github.com/v3danth/free-chat/internal/httpx"
	"github.com/v3danth/free-chat/internal/ratelimit"
)

// Names is every event the page may send. Anything else is dropped, so a
// script cannot fill memory with made-up names. web/core/events.js sends
// these; add a name in both places.
var Names = map[string]bool{
	"enter_tab_guest": true, "enter_tab_signin": true, "enter_tab_join": true,
	"enter_send_guest": true, "enter_send_signin": true, "enter_send_join": true,
	"enter_done_guest": true, "enter_done_signin": true, "enter_done_join": true,
	"me_open": true, "rooms_open": true, "room_switch": true,
	"card_open": true, "knock_open": true, "share_open": true,
	"photo_pick": true, "voice_start": true, "report_open": true,
	"letters_open": true, "desk_open": true,
}

const (
	hours = 24
	// maxPerSend caps one name's count in one report: a page batches at
	// most a minute of taps.
	maxPerSend = 50
)

var errTooMany = apperr.New(apperr.RateLimited, "too many event reports")

// Counter holds 24 hourly buckets.
type Counter struct {
	mu      sync.Mutex
	buckets [hours]map[string]int
	stamps  [hours]int64 // the hour each bucket holds
}

func NewCounter() *Counter { return &Counter{} }

// Add counts n of name at now. Unknown names are dropped.
func (c *Counter) Add(name string, n int, now time.Time) {
	if !Names[name] || n <= 0 {
		return
	}
	hour := now.Unix() / 3600
	i := hour % hours
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stamps[i] != hour || c.buckets[i] == nil {
		c.buckets[i], c.stamps[i] = make(map[string]int, len(Names)), hour
	}
	c.buckets[i][name] += min(n, maxPerSend)
}

// Last24h is each name's count over the last 24 hours.
func (c *Counter) Last24h(now time.Time) map[string]int {
	oldest := now.Unix()/3600 - hours + 1
	out := make(map[string]int, len(Names))
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, b := range c.buckets {
		if c.stamps[i] < oldest {
			continue
		}
		for name, n := range maps.All(b) {
			out[name] += n
		}
	}
	return out
}

// Routes:
//
//	POST /events  anyone; {"events": {"name": count}} -> 204
//
// No login: the entry page counts too. keyOf is a rate-limit key (a hash
// of the IP); each may send 30 reports in 10 minutes.
func Routes(mux *http.ServeMux, c *Counter, keyOf func(*http.Request) uint64) {
	limit := ratelimit.New(ratelimit.Config{Rate: 30, Window: 10 * time.Minute})
	mux.HandleFunc("POST /events", func(w http.ResponseWriter, r *http.Request) {
		if !limit.Allow(keyOf(r)) {
			httpx.Error(w, errTooMany)
			return
		}
		req, err := httpx.DecodeJSON[struct {
			Events map[string]int `json:"events"`
		}](w, r)
		if err == nil {
			now := time.Now()
			for name, n := range req.Events {
				c.Add(name, n, now)
			}
		}
		httpx.NoContent(w, err)
	})
}
