package chat

import (
	"strings"
	"sync/atomic"

	"github.com/v3danth/free-chat/internal/message"
	"github.com/v3danth/free-chat/internal/user"
)

// hubStats are cumulative counts for the capacity monitor. They are
// atomic, so a hot path pays one add and takes no lock.
type hubStats struct {
	connects, upgradeFailures, slowDrops, lines, storeDrops atomic.Int64
	// busyRefusals counts connections turned away while the sender was
	// behind (Hub.busy).
	busyRefusals atomic.Int64
	// online mirrors len(Hub.clients) for readers that take no lock: every
	// writePump reads it to size its write window.
	online atomic.Int64
}

// Counts is what the hub has seen since it started, for the capacity
// monitor (see internal/capacity).
type Counts struct {
	Online                                                  int
	Connects, UpgradeFailures, SlowDrops, Lines, StoreDrops int64
}

// Counts takes no hub lock, so the monitor never waits behind a broadcast.
// Slow drops include the shared sender's: sockets it dropped for a full
// queue or a backlog, and send errors.
func (h *Hub) Counts() Counts {
	slow := h.stats.slowDrops.Load()
	if h.sender != nil {
		slow += h.sender.Stats().Drops
	}
	return Counts{Online: int(h.stats.online.Load()), Connects: h.stats.connects.Load(), UpgradeFailures: h.stats.upgradeFailures.Load(),
		SlowDrops: slow, Lines: h.stats.lines.Load(), StoreDrops: h.stats.storeDrops.Load()}
}

// store queues m for the database and counts it, and counts it again when
// the writer's queue is full and it is dropped.
func (h *Hub) store(m message.Message) {
	h.stats.lines.Add(1)
	if !h.Writer.Enqueue(m) {
		h.stats.storeDrops.Add(1)
	}
}

// Snapshot counts who is connected right now, for the control panel.
type Snapshot struct {
	Online    int            `json:"online"`
	Guests    int            `json:"guests"`
	Members   int            `json:"members"`
	Staff     int            `json:"staff"`
	Countries map[string]int `json:"countries"`
	Tags      map[string]int `json:"tags"` // lowercased, so "Music" and "music" count together
	Knocks    int            `json:"knocks_waiting"`
	OpenDoors int            `json:"open_chats"`
}

func (h *Hub) Snapshot() Snapshot {
	h.mu.RLock()
	defer h.mu.RUnlock()
	s := Snapshot{Online: len(h.clients), Countries: map[string]int{}, Tags: map[string]int{}}
	for _, c := range h.clients {
		u := c.user
		if u.Kind == user.KindGuest {
			s.Guests++
		} else {
			s.Members++
		}
		if u.Role.AtLeast(user.RoleModerator) {
			s.Staff++
		}
		country := u.Country
		if country == "" {
			country = "unknown"
		}
		s.Countries[country]++
		for _, tag := range u.Profile.Tags {
			s.Tags[strings.ToLower(tag)]++
		}
	}
	for _, d := range h.doors {
		if d.open {
			s.OpenDoors++
		} else {
			s.Knocks++
		}
	}
	return s
}
