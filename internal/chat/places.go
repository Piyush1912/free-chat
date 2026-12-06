package chat

import (
	"cmp"
	"context"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/v3danth/free-chat/internal/geo"
	"github.com/v3danth/free-chat/internal/rooms"
	"github.com/v3danth/free-chat/internal/text"
)

// Place rooms: everyone is in the main room, their country's room, their
// city's room and a room for each tag on their card at once, and the rooms
// open by themselves when the first person from there, or with that tag,
// arrives. Places come from the address a socket connects from (geo) and
// are never stored with the person; tags are already public on the card.
// A tag room's key is "#" and the tag in lower case, so "Music" and
// "music" share one.

// PlaceRooms opens and closes place rooms in the database (rooms.SQLiteStore).
type PlaceRooms interface {
	OpenPlace(ctx context.Context, place, name string) (rooms.Room, error)
	ClosePlace(ctx context.Context, id uint64) error
}

const (
	// placeShowFrom is how many people a place room needs before it is the
	// room a person sees first. A lone person shown an empty city room sees
	// nobody; with fewer here, they see the next room out (country, then
	// main) and are still in this one as it fills.
	placeShowFrom = 5
	// placeIdle is how long a place room stays open with nobody in it. A
	// reload or a dropped phone comes back well within it.
	placeIdle = 10 * time.Minute
	// maxRoomName is the room name's limit in the database.
	maxRoomName = 64
)

// placeOf is where a socket connecting from ip is, or nowhere when the
// server has no place lookup.
func (h *Hub) placeOf(ip string) geo.Place {
	if h.Place == nil {
		return geo.Place{}
	}
	return h.Place(ip)
}

// cityRoomName is the name of the city room for p, "" when p has no city
// room. The card shows it as the city, so a card and the city entry in
// that person's hello.places always say the same thing.
func cityRoomName(p geo.Place) string {
	if p.Country == "" || p.City == "" {
		return ""
	}
	return text.Truncate(p.City, maxRoomName)
}

// placeRoomsFor is the place rooms for someone at p, the most specific
// first (city, then country), opened if need be. hideCity leaves the city
// room out: a person who hides their city is placed by country only. It
// reads the database only for a place with no open room, outside the hub
// lock.
func (h *Hub) placeRoomsFor(ctx context.Context, p geo.Place, hideCity bool) []uint64 {
	if h.PlaceRooms == nil || p.Country == "" {
		return nil
	}
	ids := make([]uint64, 0, 2)
	if city := cityRoomName(p); city != "" && !hideCity {
		if id, ok := h.placeRoom(ctx, p.Country+"/"+p.City, city); ok {
			ids = append(ids, id)
		}
	}
	if id, ok := h.placeRoom(ctx, p.Country, cmp.Or(p.CountryName, p.Country)); ok {
		ids = append(ids, id)
	}
	return ids
}

// placeRoom is the open room for place, opening it in the database first
// when there is none.
func (h *Hub) placeRoom(ctx context.Context, place, name string) (uint64, bool) {
	h.mu.RLock()
	id, ok := h.placeRooms[place]
	h.mu.RUnlock()
	if ok {
		return id, true
	}
	r, err := h.PlaceRooms.OpenPlace(ctx, place, text.Truncate(name, maxRoomName))
	if err != nil {
		slog.Warn("open place room", "err", err)
		return 0, false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if id, ok := h.placeRooms[place]; ok { // someone else from there was quicker
		return id, true
	}
	h.addRoomLocked(r)
	return r.ID, true
}

// addRoomLocked makes r live in memory. The caller holds h.mu.
func (h *Hub) addRoomLocked(r rooms.Room) {
	rm := h.newRoom(r)
	rm.emptySince = time.Now()
	h.rooms[r.ID] = rm
	at, _ := slices.BinarySearch(h.order, r.ID)
	h.order = slices.Insert(h.order, at, r.ID)
	if r.Place != "" {
		h.placeRooms[r.Place] = r.ID
	}
}

// firstRoomLocked is the room c sees first: the most specific of its place
// rooms with placeShowFrom people in it, or the main room. The caller holds
// h.mu.
func (h *Hub) firstRoomLocked(places []uint64) uint64 {
	for _, id := range places {
		if r, ok := h.rooms[id]; ok && len(r.members) >= placeShowFrom {
			return id
		}
	}
	return rooms.Main
}

// placeViewsLocked names c's place rooms for hello. The caller holds h.mu.
func (h *Hub) placeViewsLocked(places []uint64) []roomView {
	views := make([]roomView, 0, len(places))
	for _, id := range places {
		if r, ok := h.rooms[id]; ok {
			views = append(views, roomView{ID: id, Name: r.name})
		}
	}
	return views
}

// tagRoomsFor is the room for each of tags, opened if need be. A card has
// at most three tags (user.ParseTags), so a person is in six rooms at most.
func (h *Hub) tagRoomsFor(ctx context.Context, tags []string) []uint64 {
	if h.PlaceRooms == nil {
		return nil
	}
	ids := make([]uint64, 0, len(tags))
	for _, tag := range tags {
		if id, ok := h.placeRoom(ctx, "#"+strings.ToLower(tag), "#"+tag); ok {
			ids = append(ids, id)
		}
	}
	return ids
}

// joinOwnRooms puts c in the main room, its place rooms and its tag rooms,
// right after hello, so it hears all of them; each sends its history. A
// room the person left stays left, and one they joined is joined again
// (choices.go): hello told the page the same list.
func (h *Hub) joinOwnRooms(c *Client) {
	h.mu.Lock()
	start := h.startRoomsLocked(c)
	h.mu.Unlock()
	for _, id := range start {
		if err := h.join(c, id); err != nil {
			slog.Debug("join own room", "room", id, "err", err)
		}
	}
}

// RunPlaceSweep closes place rooms that have been empty for placeIdle, so
// rooms for places nobody is from today do not pile up.
func (h *Hub) RunPlaceSweep(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			for _, id := range h.idlePlaceRooms(now) {
				if err := h.withDB(func(ctx context.Context) error { return h.PlaceRooms.ClosePlace(ctx, id) }); err != nil {
					slog.Warn("close place room", "room", id, "err", err)
				}
			}
		}
	}
}

// idlePlaceRooms takes place rooms empty since before now-placeIdle out of
// memory and returns their ids, to close in the database.
func (h *Hub) idlePlaceRooms(now time.Time) []uint64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	var idle []uint64
	for id, r := range h.rooms {
		if r.place == "" || len(r.members) > 0 || now.Sub(r.emptySince) < placeIdle {
			continue
		}
		delete(h.rooms, id)
		delete(h.placeRooms, r.place)
		h.order = slices.DeleteFunc(h.order, func(rid uint64) bool { return rid == id })
		idle = append(idle, id)
	}
	return idle
}
