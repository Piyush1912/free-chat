package chat

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/gorilla/websocket"

	"github.com/v3danth/free-chat/internal/fanout"
)

// fanoutQueue is how many frames may wait for one socket on the fan-out
// path. It is far deeper than sendBuffer because one goroutine writes every
// socket: when the core is busy (a crowd joining), every socket falls
// behind at once, and a shallow queue dropped 9,208 of 12,000 people
// together in the load test. A queued frame is a shared slice (24 bytes),
// and the backlog per socket is still capped in bytes (MaxPending).
const fanoutQueue = 2048

// newFanout starts the shared sender: every socket written from one
// goroutine, each pass's sends handed to the kernel in one io_uring call or
// as one non-blocking write per socket (docs/perf/design-sqlite-and-event-loop.md). It keeps this package's
// batching: frames joined one per line, the write window that grows with
// the crowd, deflate from compressFrom, pings and writeWait. It returns
// nil, after saying why, when it cannot start (Ring mode without io_uring);
// sockets then get a writer goroutine each.
// hiddenTabEvery is how often a hidden tab is written to. A second keeps
// knocks and unread counts on time for the title and sounds, and cuts a
// hidden tab's writes about 25 times at the 40 ms window.
const hiddenTabEvery = time.Second

func newFanout(stats *hubStats, mode fanout.Mode) *fanout.Sender {
	s, err := fanout.New(fanout.Options{
		Mode:         mode,
		Window:       func() time.Duration { return coalesceWindow(stats.online.Load()) },
		Separator:    []byte("\n"),
		MaxBatch:     maxBatch,
		MaxQueue:     fanoutQueue,
		CompressFrom: compressFrom,
		PingEvery:    pingPeriod,
		CloseWait:    writeWait,
		// A hidden tab is written to once a second, not every window:
		// nobody sees it until it comes back, and then it flushes at once.
		BackgroundEvery: hiddenTabEvery,
	})
	if err != nil {
		slog.Warn("shared sender off, using a writer per socket", "err", err)
		return nil
	}
	slog.Info("shared sender on", "mode", mode)
	return s
}

// newReader starts the epoll reader for the sender's sockets, or returns
// nil, after saying why, where it cannot run (off Linux).
func newReader() *fanout.Reader {
	r, err := fanout.NewReader(fanout.ReaderOptions{Limit: maxFrameBytes, IdleTimeout: pongWait})
	if err != nil {
		slog.Info("epoll reader off, a reader per socket", "err", err)
		return nil
	}
	slog.Info("epoll reader on")
	return r
}

// admitLag is how far behind the shared sender may be before new sockets
// are turned away (Hub.busy). A pass normally takes well under the write
// window (at most 200 ms); one taking a second means the core is full.
const admitLag = time.Second

// busy reports that new connections should wait. Past its capacity the
// shared sender falls behind for every socket at once, and in the load test
// a join ramp past it dropped most of the room together (5,599 of 12,000).
// Turning newcomers away for a few seconds keeps the people already here,
// and they come back when it has caught up. The goroutine path has no such
// signal and always admits.
func (h *Hub) busy() bool {
	return h.senderLag != nil && h.senderLag() > admitLag
}

// attachFanout moves c onto the shared sender before it is registered, so
// its hello goes the same way. It reports false when c must keep the
// goroutine path (no sender, or a socket without a descriptor).
func (c *Client) attachFanout(s *fanout.Sender, conn *websocket.Conn, r *http.Request) bool {
	if s == nil {
		return false
	}
	fc, err := s.Attach(conn, fanout.OffersDeflate(r))
	if err != nil {
		return false
	}
	c.fan, c.send = fc, nil
	return true
}
