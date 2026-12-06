package uievents

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCountsLastDayOnly(t *testing.T) {
	c := NewCounter()
	now := time.Unix(1_800_000_000, 0)
	c.Add("enter_tab_join", 2, now.Add(-25*time.Hour))
	c.Add("enter_tab_join", 3, now.Add(-2*time.Hour))
	c.Add("enter_tab_join", 1, now)
	c.Add("made_up", 9, now)
	c.Add("me_open", 1000, now)
	got := c.Last24h(now)
	if got["enter_tab_join"] != 4 || got["made_up"] != 0 || got["me_open"] != maxPerSend {
		t.Fatalf("counts = %v", got)
	}
}

// A bucket reused a day later starts empty.
func TestBucketsRollOver(t *testing.T) {
	c := NewCounter()
	now := time.Unix(1_800_000_000, 0)
	c.Add("card_open", 5, now)
	later := now.Add(24 * time.Hour)
	c.Add("card_open", 1, later)
	if got := c.Last24h(later)["card_open"]; got != 1 {
		t.Fatalf("card_open = %d after a day, want 1", got)
	}
}

func TestRoute(t *testing.T) {
	mux := http.NewServeMux()
	c := NewCounter()
	Routes(mux, c, func(*http.Request) uint64 { return 1 })
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/events", strings.NewReader(`{"events":{"rooms_open":2,"nope":1}}`)))
	if rec.Code != http.StatusNoContent || c.Last24h(time.Now())["rooms_open"] != 2 {
		t.Fatalf("status %d, counts %v", rec.Code, c.Last24h(time.Now()))
	}
}
