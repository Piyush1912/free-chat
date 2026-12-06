package clienterrors

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCounterKeepsOnlyTheCodesWords(t *testing.T) {
	c := NewCounter()
	now := time.Unix(1_800_000_000, 0)
	for range 3 {
		c.Add("TypeError: x is undefined\n    at draw (people.js:10)", "https://drift.example/app-abc.js?v=1 10:5", now)
	}
	c.Add("ReferenceError: y", "/chunk-1.js 3:1", now)
	c.Add("Script error.", "chrome-extension://abc/inject.js 1:1", now)
	c.Add("", "/x.js", now)
	top := c.Top(10)
	if len(top) != 3 || top[0].Count != 3 || top[0].Message != "TypeError: x is undefined" || top[0].Source != "/app-abc.js 10:5" {
		t.Fatalf("top = %+v", top)
	}
	for _, k := range top {
		if strings.Contains(k.Source, "extension") || strings.Contains(k.Source, "?") {
			t.Fatalf("kept %q", k.Source)
		}
	}
	if c.Total() != 5 {
		t.Fatalf("total = %d", c.Total())
	}
}

func TestCounterIsBounded(t *testing.T) {
	c := NewCounter()
	for i := range maxKinds + 50 {
		c.Add(fmt.Sprintf("Error %d", i), "/a.js", time.Now())
	}
	if len(c.kinds) != maxKinds || c.other != 50 {
		t.Fatalf("kinds %d other %d", len(c.kinds), c.other)
	}
	c.Add(strings.Repeat("é", 500), "/a.js", time.Now())
}

func TestRouteIsRateLimited(t *testing.T) {
	mux := http.NewServeMux()
	c := NewCounter()
	Routes(mux, c, func(*http.Request) uint64 { return 1 })
	status := 0
	for range 21 {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("POST", "/client-errors", strings.NewReader(`{"message":"Error: boom","source":"/a.js 1:1"}`)))
		status = rec.Code
	}
	if status != http.StatusTooManyRequests || c.Total() != 20 {
		t.Fatalf("21st report: %d, counted %d", status, c.Total())
	}
}
