package chat

import (
	"strings"

	"github.com/v3danth/free-chat/internal/busy"
)

// PlaceCounts is how many people are in each city and country room now,
// keyed by place ("IN", "IN/Mumbai"), for the busy-hours sampler. Tag
// rooms are left out: a tag is not a place.
func (h *Hub) PlaceCounts() map[string]int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	counts := make(map[string]int, len(h.placeRooms))
	for place, id := range h.placeRooms {
		if strings.HasPrefix(place, "#") {
			continue
		}
		if r, ok := h.rooms[id]; ok {
			counts[place] = len(r.members)
		}
	}
	return counts
}

// SetBusy replaces every place's busiest window, which hello reads.
func (h *Hub) SetBusy(windows map[string]busy.Window) {
	h.mu.Lock()
	h.busyHours = windows
	h.mu.Unlock()
}

// busyLocked is the busiest window of the first of places (city, then
// country) that has one, or nil when none has enough samples yet. The
// caller holds h.mu.
func (h *Hub) busyLocked(places []uint64) *busyView {
	for _, id := range places {
		r, ok := h.rooms[id]
		if !ok {
			continue
		}
		if w, ok := h.busyHours[r.place]; ok {
			return &busyView{PlaceID: id, FromUTC: w.From, ToUTC: w.To}
		}
	}
	return nil
}
