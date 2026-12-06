package chat

import (
	"encoding/json"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/v3danth/free-chat/internal/fanout"
	"github.com/v3danth/free-chat/internal/user"
)

const (
	writeWait     = 10 * time.Second
	pongWait      = 60 * time.Second
	pingPeriod    = pongWait * 9 / 10
	maxFrameBytes = 16 << 10
	sendBuffer    = 256
	// compressFrom is the smallest frame worth deflating. Chat lines are a
	// few hundred bytes and go out as they are; hello and history are tens
	// to hundreds of kilobytes of JSON and shrink several times over.
	compressFrom = 2 << 10
	// maxBatch caps one coalesced message (see batchQueued).
	maxBatch = 64 << 10
	// minWindow, windowPerPerson and maxWindow set the shortest gap between
	// two writes to one connection (see coalesceWindow and holdBack). In a
	// room of 1,000 with 100 talking, one write per frame was 87% of the
	// server's CPU.
	minWindow       = 40 * time.Millisecond
	windowPerPerson = 20 * time.Microsecond
	maxWindow       = 200 * time.Millisecond
	// hurryAt is how deep the queue may get before a held-back write goes
	// out at once: a join or leave storm (1,000 presence frames in a few
	// milliseconds) would otherwise fill it during the wait and the
	// listener would be dropped as too slow.
	hurryAt = sendBuffer / 2
)

type Client struct {
	uid  uint64
	conn *websocket.Conn
	send chan []byte
	// hurry wakes a held-back writer once the queue reaches hurryAt.
	hurry chan struct{}
	// stats is the hub's: drops are counted there, and the number online
	// sets the write window. Nil in tests that need neither.
	stats *hubStats

	mu     sync.Mutex // guards closed and the close of send
	closed bool
	// places are this person's place rooms, city first (places.go). Set
	// before the client is registered and never changed.
	places []uint64
	// city is the name of the city this socket connects from, the same
	// as its city room's (cityRoomName). It is kept even when the person
	// hides it, so turning the setting off shows it again at once. Never
	// changed.
	city string
	// tagRooms are the rooms for the tags on this person's card, as they
	// were when the socket connected.
	tagRooms []uint64
	// fan writes this socket from the hub's shared sender (fanout.go)
	// instead of send and writePump; nil on the goroutine path.
	fan *fanout.Conn

	// Guarded by Hub.mu.
	user  user.User
	since time.Time
	// card is user's Card, encoded once per change rather than once per
	// reader, for hello's list of chats. compact is the same card in the
	// short form (compactCard) that the people list and every presence
	// notice carry.
	card    json.RawMessage
	compact json.RawMessage
	rooms   map[uint64]struct{}
	blocked map[uint64]struct{}
	spam    spamRecord
}

func newClient(u user.User, blocked map[uint64]struct{}, conn *websocket.Conn, stats *hubStats, city string) *Client {
	c := &Client{
		uid:     u.ID,
		city:    city,
		stats:   stats,
		conn:    conn,
		send:    make(chan []byte, sendBuffer),
		hurry:   make(chan struct{}, 1),
		user:    u,
		since:   time.Now(),
		rooms:   make(map[uint64]struct{}),
		blocked: blocked,
	}
	c.refreshCardLocked()
	return c
}

// refreshCardLocked re-encodes the card after c.user changes. The caller
// holds Hub.mu, or owns c before it is registered.
func (c *Client) refreshCardLocked() {
	card := user.ToCard(c.user, c.since)
	if !c.user.Settings.HideCity {
		card.City = c.city
	}
	c.card, c.compact = encode(card), compactCard(card)
}

// id never changes, so it needs no lock (c.user is replaced under Hub.mu).
func (c *Client) id() uint64 { return c.uid }

// deliver queues a frame without blocking. A client that cannot keep up is
// disconnected rather than silently missing messages.
func (c *Client) deliver(frame []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	if c.fan != nil {
		c.fan.Send(frame) // a full queue drops the socket; the sender counts it
		return
	}
	select {
	case c.send <- frame:
		if len(c.send) >= hurryAt {
			select {
			case c.hurry <- struct{}{}:
			default: // already woken
			}
		}
	default:
		if c.stats != nil {
			c.stats.slowDrops.Add(1)
		}
		c.closeLocked()
	}
}

// close is idempotent. Frames already queued are still written first, then
// writePump closes the socket.
func (c *Client) close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closeLocked()
}

// On the fan-out path the sender sends what is queued, then a close
// frame, then closes the socket.
func (c *Client) closeLocked() {
	if c.closed {
		return
	}
	c.closed = true
	if c.fan != nil {
		c.fan.Close()
		return
	}
	close(c.send)
}

// readPump owns all reads. Deadlines are refreshed by pongs, so a dead peer
// is detected within pongWait instead of holding the connection forever.
func (c *Client) readPump(h *Hub) {
	defer h.unregister(c)

	c.conn.SetReadLimit(maxFrameBytes)
	if err := c.conn.SetReadDeadline(time.Now().Add(pongWait)); err != nil {
		return
	}
	c.conn.SetPongHandler(func(string) error {
		return c.conn.SetReadDeadline(time.Now().Add(pongWait))
	})

	for {
		_, raw, err := c.conn.ReadMessage()
		if err != nil {
			return
		}
		c.handle(h, raw)
	}
}

// handle runs one message from the client, from readPump or the epoll
// reader: parse, dispatch, and answer a refusal with an error frame.
func (c *Client) handle(h *Hub, raw []byte) {
	cmd, err := parseCommand(raw)
	if err == nil {
		err = h.dispatch(c, cmd)
	}
	if err != nil {
		c.deliver(errorFrame(err))
	}
}

// epollClient adapts a client to fanout.ReadHandler for the epoll reader.
type epollClient struct {
	h *Hub
	c *Client
}

func (e epollClient) Message(raw []byte) { e.c.handle(e.h, raw) }
func (e epollClient) Closed()            { e.h.unregister(e.c) }

// writePump owns all writes, including keep-alive pings.
func (c *Client) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		// Nothing drains the queue from here on, so stop filling it: a
		// connection that died is not a listener falling behind, and must
		// not count as one in the capacity monitor.
		c.close()
		_ = c.conn.Close()
	}()

	var scratch []byte
	var lastWrite time.Time
	for {
		select {
		case frame, ok := <-c.send:
			if !ok {
				_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
				_ = c.conn.WriteMessage(websocket.CloseMessage, nil)
				return
			}
			if wait := holdBack(lastWrite, time.Now(), c.window()); wait > 0 && len(c.send) < hurryAt {
				c.waitOrHurry(wait) // frames queue up behind this one meanwhile
			}
			if err := c.conn.SetWriteDeadline(time.Now().Add(writeWait)); err != nil {
				return
			}
			msg, buf, closed := batchQueued(scratch, frame, c.send)
			scratch = buf
			c.conn.EnableWriteCompression(len(msg) >= compressFrom)
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
			lastWrite = time.Now()
			if closed {
				_ = c.conn.WriteMessage(websocket.CloseMessage, nil)
				return
			}
		case <-ticker.C:
			if err := c.conn.SetWriteDeadline(time.Now().Add(writeWait)); err != nil {
				return
			}
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// window is the current gap between writes to this connection.
func (c *Client) window() time.Duration {
	if c.stats == nil {
		return minWindow
	}
	return coalesceWindow(c.stats.online.Load())
}

// coalesceWindow grows with the number online, because the server's cost
// is one write per listener per window: with a fixed window, CPU grows with
// the crowd until the one core saturates (4,900 people at 40 ms). Up to
// 2,000 online the window stays at 40 ms; past that it grows in step with
// the crowd, so writes a second stay level, up to 200 ms at 10,000. The
// cap was 100 ms (5,000) until sends were measured at two thirds of the
// CPU at 10,000 people: a longer window halves them, for at most 0.1 s
// more delay in the biggest rooms. It delays only frames that follow a
// write closely, so a quiet chat still sends at once.
func coalesceWindow(online int64) time.Duration {
	return min(maxWindow, max(minWindow, time.Duration(online)*windowPerPerson))
}

// waitOrHurry waits d, or less if the queue fills to hurryAt meanwhile.
func (c *Client) waitOrHurry(d time.Duration) {
	select {
	case <-c.hurry: // a stale wake-up only ends one wait early
	default:
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
	case <-c.hurry:
	}
}

// holdBack is how long to wait before writing, so a connection is written
// at most once per window. It is a hybrid of sending at once and
// batching on a timer: a frame after a quiet spell goes out immediately (a
// one-to-one chat feels instant), while frames that follow a write closely
// wait out the rest of the window and leave together with everything that
// arrived meanwhile. The added delay is bounded by the window, and a busy
// room costs each listener a fixed number of writes a second however many
// people talk.
func holdBack(lastWrite, now time.Time, window time.Duration) time.Duration {
	return max(0, window-now.Sub(lastWrite))
}

// batchQueued joins first with the frames already waiting behind it, one
// per line, so they go out in one write. Each write is a system call, and
// a busy room made those 91% of the server's CPU. With nothing waiting it
// returns first as it is, so a quiet connection gains no delay and no copy;
// under load batches grow by themselves. JSON never holds a raw newline,
// which makes it a safe separator. scratch is reused between calls and
// returned grown; closed reports that the queue was closed while draining.
func batchQueued(scratch, first []byte, queue <-chan []byte) (msg, grown []byte, closed bool) {
	msg, grown = first, scratch[:0]
	for len(msg) < maxBatch {
		select {
		case next, ok := <-queue:
			if !ok {
				return msg, grown, true
			}
			if len(grown) == 0 {
				grown = append(grown, first...)
			}
			grown = append(append(grown, '\n'), next...)
			msg = grown
		default:
			return msg, grown, false
		}
	}
	return msg, grown, false
}
