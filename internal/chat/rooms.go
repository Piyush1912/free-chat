package chat

import (
	"slices"
	"time"

	"github.com/v3danth/free-chat/internal/fanout"
	"github.com/v3danth/free-chat/internal/karma"
	"github.com/v3danth/free-chat/internal/message"
	"github.com/v3danth/free-chat/internal/rooms"
)

type room struct {
	id      uint64
	name    string
	members map[*Client]struct{}
	recent  []chatEvent // oldest first, at most HistoryLimit
	// topic is the room's log on the shared sender (nil without one):
	// a line is published once and every member on the sender reads it
	// from there (docs/perf/design-room-log.md). plain are the members
	// the sender could not take, who still get each line queued.
	topic *fanout.Topic
	plain map[*Client]struct{}
	// place is a place room's location ("IN", "IN/Mumbai"); empty for the
	// main room and admins' rooms. emptySince is when its last member
	// left, for RunPlaceSweep.
	place      string
	emptySince time.Time
}

func (r *room) push(ev chatEvent, limit int) {
	if limit <= 0 {
		return
	}
	if len(r.recent) == limit {
		r.recent = slices.Delete(r.recent, 0, 1)
	}
	r.recent = append(r.recent, ev)
}

func (h *Hub) join(c *Client, rid uint64) error {
	h.mu.Lock()
	r, ok := h.rooms[rid]
	if !ok {
		h.mu.Unlock()
		return errNoRoom
	}
	_, already := r.members[c]
	r.members[c] = struct{}{}
	c.rooms[rid] = struct{}{}
	history := make([]chatEvent, 0, len(r.recent))
	for _, ev := range r.recent {
		if _, hidden := c.blocked[ev.SenderID]; !hidden {
			history = append(history, ev)
		}
	}
	// History is queued before c reads the room's log, under the same
	// lock as the snapshot, so no line is missed or sent twice and the
	// history comes first.
	c.deliver(historyFrame(rid, history))
	// Joining a room one is already in (the server puts everyone in their
	// own rooms on arrival) only sends the history again: subscribing anew
	// would move c's place in the room's log to now and skip lines in
	// flight.
	if already {
		h.mu.Unlock()
		return nil
	}
	if r.topic != nil && c.fan != nil {
		r.topic.Subscribe(c.fan)
	} else {
		r.plain[c] = struct{}{}
	}
	h.mu.Unlock()
	return nil
}

func (h *Hub) sendRoom(c *Client, cmd roomSendCmd) error {
	h.mu.RLock()
	_, member := c.rooms[cmd.room]
	h.mu.RUnlock()
	if !member {
		return errNotInRoom
	}

	out, err := h.prepare(c, cmd.content, cmd.mediaID, cmd.confirm, destination{room: cmd.room})
	if err != nil {
		return err
	}
	m := message.NewRoom(h.IDs.Next(), cmd.room, c.id(), out.name, out.body, out.att.ID)
	m.ViewOnce = cmd.once
	ev := roomEvent(m, h.roomImage(m, out.att), out.filtered)
	frame := roomLineFrame(ev)

	h.mu.Lock()
	if r, ok := h.rooms[cmd.room]; ok {
		r.push(ev, h.HistoryLimit)
		h.broadcastRoomLocked(r, frame, c)
	}
	h.mu.Unlock()

	if out.att.ID != 0 {
		h.karma(c.id(), karma.ImageShared)
	}
	h.store(m)
	return nil
}

// newRoom is an empty live room, with its log when there is a sender.
func (h *Hub) newRoom(r rooms.Room) *room {
	rm := &room{id: r.ID, name: r.Name, place: r.Place, members: make(map[*Client]struct{}), plain: make(map[*Client]struct{})}
	if h.sender != nil {
		rm.topic = h.sender.NewTopic()
	}
	return rm
}

// broadcastRoomLocked sends frame to everyone in r, except anyone on
// either side of a block with from (nil: no one is skipped). On the
// shared sender this is one publish, whatever the room's size; the skip
// list comes from from's own block set, which holds both directions
// (block and unblock update both people), so it costs the blocks, not the
// room. The caller holds h.mu.
func (h *Hub) broadcastRoomLocked(r *room, frame []byte, from *Client) {
	if r.topic != nil {
		var skip []*fanout.Conn
		if from != nil {
			for uid := range from.blocked {
				if m := h.clients[uid]; m != nil && m.fan != nil {
					if _, in := r.members[m]; in {
						skip = append(skip, m.fan)
					}
				}
			}
		}
		r.topic.Publish(frame, skip)
	}
	members := r.members
	if r.topic != nil {
		members = r.plain
	}
	for m := range members {
		if from == nil || !blockedLocked(m, from) {
			m.deliver(frame)
		}
	}
}

// OpenRoom shows an admin's new or reopened room to everyone at once, so
// no restart is needed. Opening a room that is already live renames it.
func (h *Hub) OpenRoom(r rooms.Room) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if rm, ok := h.rooms[r.ID]; ok {
		rm.name = r.Name
	} else {
		h.rooms[r.ID] = h.newRoom(r)
		// Ids grow with age, so a reopened room goes back to its old place.
		at, _ := slices.BinarySearch(h.order, r.ID)
		h.order = slices.Insert(h.order, at, r.ID)
	}
	h.broadcastRoomsLocked()
}

// RenameRoom shows a room's new name to everyone. A room that is not live
// is left alone.
func (h *Hub) RenameRoom(id uint64, name string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	rm, ok := h.rooms[id]
	if !ok {
		return
	}
	rm.name = name
	h.broadcastRoomsLocked()
}

// CloseRoom takes a room away from everyone. Its members stop getting its
// lines at once; their clients see it gone from the list and move to the
// main room. It returns the name the room had, for the audit log.
func (h *Hub) CloseRoom(id uint64) (name string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	rm, ok := h.rooms[id]
	if !ok {
		return ""
	}
	for member := range rm.members {
		delete(member.rooms, id)
		if rm.topic != nil && member.fan != nil {
			rm.topic.Unsubscribe(member.fan)
		}
	}
	delete(h.rooms, id)
	delete(h.placeRooms, rm.place)
	h.order = slices.DeleteFunc(h.order, func(rid uint64) bool { return rid == id })
	h.broadcastRoomsLocked()
	return rm.name
}

// RoomSizes counts who is in each live room, for the desk.
func (h *Hub) RoomSizes() map[uint64]int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	sizes := make(map[uint64]int, len(h.rooms))
	for id, rm := range h.rooms {
		sizes[id] = len(rm.members)
	}
	return sizes
}

// broadcastRoomsLocked rebuilds the room list and sends it to everyone.
// The frame is encoded once and the same bytes go to every socket; room
// changes are rare admin actions, so one pass over clients is fine. The
// caller holds h.mu.
func (h *Hub) broadcastRoomsLocked() {
	h.roomList = h.roomListLocked()
	frame := encode(roomsEvent{Type: "rooms", Rooms: h.roomList})
	for _, c := range h.clients {
		c.deliver(frame)
	}
}

// roomListLocked is the live rooms everyone may pick, in the order people
// see them: the main room and admins' rooms. Place rooms are not in it;
// each person gets their own in hello. It is a fresh slice each time, so
// hello can share the cached one without a copy. The caller holds h.mu.
func (h *Hub) roomListLocked() []roomView {
	list := make([]roomView, 0, len(h.order))
	for _, rid := range h.order {
		if r := h.rooms[rid]; r.place == "" {
			list = append(list, roomView{ID: rid, Name: r.name})
		}
	}
	return list
}
