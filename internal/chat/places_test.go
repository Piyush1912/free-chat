package chat

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/geo"
	"github.com/v3danth/free-chat/internal/rooms"
)

// memPlaces is an in-memory PlaceRooms.
type memPlaces struct {
	mu     sync.Mutex
	next   uint64
	opened map[string]uint64
	closed []uint64
}

func (m *memPlaces) OpenPlace(_ context.Context, place, name string) (rooms.Room, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.opened == nil {
		m.opened, m.next = map[string]uint64{}, 100
	}
	id, ok := m.opened[place]
	if !ok {
		m.next++
		id = m.next
		m.opened[place] = id
	}
	return rooms.Room{ID: id, Name: name, Place: place}, nil
}

func (m *memPlaces) ClosePlace(_ context.Context, id uint64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closed = append(m.closed, id)
	return nil
}

// placeHarness is a harness whose next arrival comes from *where.
func placeHarness(t *testing.T) (*harness, *geo.Place, *memPlaces) {
	h := newHarness(t)
	where := &geo.Place{}
	store := &memPlaces{}
	h.hub.Place = func(string) geo.Place { return *where }
	h.hub.PlaceRooms = store
	return h, where, store
}

var mumbai = geo.Place{Country: "IN", CountryName: "India", City: "Mumbai"}

// helloOf is the hello a fresh socket for p gets.
func helloOf(p *peer) map[string]any { return p.reconnect() }

func viewIDs(views any) []uint64 {
	var ids []uint64
	for _, v := range views.([]any) {
		ids = append(ids, uint64(v.(map[string]any)["id"].(float64)))
	}
	return ids
}

func TestArrivalJoinsMainCountryAndCity(t *testing.T) {
	h, where, store := placeHarness(t)
	*where = mumbai
	asha := h.join("asha")
	hello := helloOf(asha)
	places := viewIDs(hello["places"])
	if len(places) != 2 || places[0] != store.opened["IN/Mumbai"] || places[1] != store.opened["IN"] {
		t.Fatalf("places = %v, opened %v", places, store.opened)
	}
	if got := uint64(hello["first_room"].(float64)); got != rooms.Main {
		t.Errorf("first room = %d with one person there, want the main room", got)
	}
	for _, r := range viewIDs(hello["rooms"]) {
		if r != rooms.Main {
			t.Errorf("a place room %d is in everyone's room list", r)
		}
	}
	seen := map[uint64]bool{}
	for range 3 {
		seen[uint64(asha.expect("history")["room_id"].(float64))] = true
	}
	if !seen[rooms.Main] || !seen[places[0]] || !seen[places[1]] {
		t.Fatalf("histories from %v, want main, city and country", seen)
	}
}

func TestFirstRoomNeedsFivePeople(t *testing.T) {
	h, where, store := placeHarness(t)
	*where = mumbai
	for _, name := range []string{"p1", "p2", "p3", "p4", "p5"} {
		h.join(name)
	}
	sixth := h.join("p6")
	if got, want := uint64(helloOf(sixth)["first_room"].(float64)), store.opened["IN/Mumbai"]; got != want {
		t.Fatalf("first room = %d with five already in Mumbai, want the city room %d", got, want)
	}
}

func TestPlaceLinesStayInPlace(t *testing.T) {
	h, where, store := placeHarness(t)
	*where = mumbai
	asha := h.join("asha")
	*where = geo.Place{Country: "IN", CountryName: "India", City: "Delhi"}
	ravi := h.join("ravi")
	city := store.opened["IN/Mumbai"]
	asha.send(map[string]any{"type": "chat", "room_id": city, "content": "anyone in Bandra?"})
	if got := asha.expect("chat"); got["content"] != "anyone in Bandra?" {
		t.Fatalf("echo = %v", got)
	}
	ravi.send(map[string]any{"type": "chat", "room_id": city, "content": "sneaking in"})
	ravi.expectError("FORBIDDEN") // not his city
	asha.send(map[string]any{"type": "chat", "room_id": store.opened["IN"], "content": "hello India"})
	if got := ravi.expect("chat"); got["content"] != "hello India" {
		t.Fatalf("ravi got %v; the country room is shared, the city room's line is not", got)
	}
}

func TestEmptyPlaceRoomsClose(t *testing.T) {
	h, where, store := placeHarness(t)
	*where = mumbai
	asha := h.join("asha")
	city := store.opened["IN/Mumbai"]
	h.drop(asha)
	if idle := h.hub.idlePlaceRooms(time.Now()); len(idle) != 0 {
		t.Fatalf("closed %v at once; a reload must find its room", idle)
	}
	idle := h.hub.idlePlaceRooms(time.Now().Add(placeIdle + time.Minute))
	if len(idle) != 2 {
		t.Fatalf("closed %v after the idle time, want the city and country rooms", idle)
	}
	h.hub.mu.RLock()
	_, cityLive := h.hub.rooms[city]
	_, mainLive := h.hub.rooms[rooms.Main]
	h.hub.mu.RUnlock()
	if cityLive || !mainLive {
		t.Fatalf("city live %v, main live %v", cityLive, mainLive)
	}
	*where = mumbai
	ravi := h.join("ravi") // the next person from Mumbai opens it again
	if places := viewIDs(helloOf(ravi)["places"]); len(places) != 2 {
		t.Fatalf("places after reopening: %v", places)
	}
}

// A room for each tag, shared whatever the case, and never the room shown
// first: location comes first.
func TestTagRooms(t *testing.T) {
	h, _, store := placeHarness(t)
	asha := h.joinTags("asha", []string{"Music", "cricket"})
	ravi := h.joinTags("ravi", []string{"music"})
	if got := viewIDs(helloOf(asha)["tag_rooms"]); len(got) != 2 || got[0] != store.opened["#music"] || got[1] != store.opened["#cricket"] {
		t.Fatalf("asha's tag rooms = %v, opened %v", got, store.opened)
	}
	music := store.opened["#music"]
	asha.send(map[string]any{"type": "chat", "room_id": music, "content": "who likes jazz?"})
	if got := ravi.expect("chat"); got["content"] != "who likes jazz?" || got["room_id"] != float64(music) {
		t.Fatalf("ravi got %v", got)
	}
	ravi.send(map[string]any{"type": "chat", "room_id": store.opened["#cricket"], "content": "hi"})
	ravi.expectError("FORBIDDEN") // not his tag
}
