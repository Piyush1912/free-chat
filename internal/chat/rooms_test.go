package chat

import (
	"testing"

	"github.com/v3danth/free-chat/internal/rooms"
)

// roomIDs reads the ids of a rooms or hello frame's room list.
func roomIDs(f map[string]any) []float64 {
	var ids []float64
	for _, r := range f["rooms"].([]any) {
		ids = append(ids, r.(map[string]any)["id"].(float64))
	}
	return ids
}

// TestRoomsOpenRenameAndCloseLive walks a room an admin opens through its
// life with two people online: it appears for both, keeps its lines to its
// own members, shows its new name, and when it closes its members can no
// longer write to it. Newcomers see the list as it is now.
func TestRoomsOpenRenameAndCloseLive(t *testing.T) {
	h := newHarness(t)
	asha, ravi := h.join("asha"), h.join("ravi")
	asha.expect("presence")
	joinRoom(asha, ravi)

	h.hub.OpenRoom(rooms.Room{ID: 5, Name: "Cricket"})
	for _, p := range []*peer{asha, ravi} {
		if ids := roomIDs(p.expect("rooms")); len(ids) != 2 || ids[1] != 5 {
			t.Fatalf("rooms after open = %v", ids)
		}
	}

	// The main room cannot be left: the server ignores it.
	asha.send(map[string]any{"type": "leave", "room_id": rooms.Main})
	asha.send(map[string]any{"type": "join", "room_id": 5})
	if hist := asha.expect("history"); hist["room_id"] != 5.0 || len(hist["messages"].([]any)) != 0 {
		t.Fatalf("a new room starts empty: %v", hist)
	}
	asha.send(map[string]any{"type": "chat", "room_id": 5, "content": "who is watching"})
	if got := asha.expect("chat"); got["room_id"] != 5.0 {
		t.Fatalf("chat = %v", got)
	}
	ravi.send(map[string]any{"type": "chat", "room_id": rooms.Main, "content": "main only"})
	if got := ravi.expect("chat"); got["content"] != "main only" {
		t.Fatalf("ravi got %v; lines from room 5 must not reach the main room", got)
	}
	if sizes := h.hub.RoomSizes(); sizes[rooms.Main] != 2 || sizes[5] != 1 {
		t.Fatalf("RoomSizes = %v", sizes)
	}

	h.hub.RenameRoom(5, "Football")
	if r := asha.expect("rooms")["rooms"].([]any)[1].(map[string]any); r["name"] != "Football" {
		t.Fatalf("renamed room = %v", r)
	}

	if name := h.hub.CloseRoom(5); name != "Football" {
		t.Fatalf("CloseRoom = %q", name)
	}
	if ids := roomIDs(asha.expect("rooms")); len(ids) != 1 {
		t.Fatalf("rooms after close = %v", ids)
	}
	asha.send(map[string]any{"type": "chat", "room_id": 5, "content": "anyone?"})
	asha.expectError("FORBIDDEN")
	asha.send(map[string]any{"type": "join", "room_id": 5})
	asha.expectError("NOT_FOUND")
	if h.hub.CloseRoom(5) != "" {
		t.Fatal("closing a closed room must do nothing")
	}

	h.hub.OpenRoom(rooms.Room{ID: 3, Name: "Night owls"})
	h.hub.OpenRoom(rooms.Room{ID: 9, Name: "Music"})
	if ids := roomIDs(h.join("kiran").reconnect()); len(ids) != 3 || ids[1] != 3 || ids[2] != 9 {
		t.Fatalf("hello rooms = %v, want main, 3, 9 in id order", ids)
	}
}
