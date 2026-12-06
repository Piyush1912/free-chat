package chat

import (
	"testing"

	"github.com/v3danth/free-chat/internal/busy"
)

// drainHistories reads the n histories joining one's own rooms sends, so
// the person is in every room before the test counts them.
func drainHistories(p *peer, n int) {
	p.t.Helper()
	for range n {
		p.expect("history")
	}
}

func TestPlaceCountsCountsCityAndCountryNotTags(t *testing.T) {
	h, where, _ := placeHarness(t)
	*where = mumbai
	drainHistories(h.joinTags("asha", []string{"music"}), 4)
	drainHistories(h.join("ravi"), 3)
	got := h.hub.PlaceCounts()
	if len(got) != 2 || got["IN/Mumbai"] != 2 || got["IN"] != 2 {
		t.Fatalf("PlaceCounts = %v; want Mumbai and India with 2 each, no tag room", got)
	}
}

func TestHelloShowsBusyHoursForTheFirstPlaceWithData(t *testing.T) {
	h, where, store := placeHarness(t)
	*where = mumbai
	asha := h.join("asha")
	if hello := helloOf(asha); hello["busy"] != nil {
		t.Fatalf("busy = %v before any data; want it left out", hello["busy"])
	}

	h.hub.SetBusy(map[string]busy.Window{"IN": {From: 14, To: 18}})
	b, _ := helloOf(asha)["busy"].(map[string]any)
	if b == nil || uint64(b["place_id"].(float64)) != store.opened["IN"] || b["from_utc"] != 14.0 || b["to_utc"] != 18.0 {
		t.Fatalf("busy = %v; want the country, 14 to 18", b)
	}

	h.hub.SetBusy(map[string]busy.Window{"IN": {From: 14, To: 18}, "IN/Mumbai": {From: 22, To: 2}})
	b, _ = helloOf(asha)["busy"].(map[string]any)
	if b == nil || uint64(b["place_id"].(float64)) != store.opened["IN/Mumbai"] || b["from_utc"] != 22.0 || b["to_utc"] != 2.0 {
		t.Fatalf("busy = %v; the city comes first", b)
	}
}
