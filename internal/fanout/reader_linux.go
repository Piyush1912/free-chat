//go:build linux

package fanout

import (
	"errors"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

// Reader reads every attached socket from one goroutine waiting on an
// epoll set, instead of a goroutine blocked on each: an idle connection
// then costs a small struct, not a stack and a read buffer (~25-30 KB).
// docs/perf/design-epoll-reads.md has the design and its rules.
//
// Lock order: Reader.mu, then Conn.mu. Nothing takes Reader.mu while
// holding a Conn's lock.
type Reader struct {
	opts ReaderOptions
	epfd int
	buf  []byte // the one read buffer, used by the loop goroutine

	mu    sync.Mutex
	conns map[int]*readConn // by descriptor

	stop, stopped chan struct{}
	closeOnce     sync.Once
}

// readConn is one socket's reading state.
type readConn struct {
	r  *Reader
	c  *Conn
	h  ReadHandler
	fd int

	// Owned by the loop goroutine.
	frames   frameReader
	lastRead time.Time

	mu      sync.Mutex
	inbox   []inboxItem
	running bool // a goroutine is handing inbox to h
	ended   bool // Closed is queued; nothing more is accepted
}

type inboxItem struct {
	payload []byte
	closed  bool
}

// NewReader starts the epoll loop.
func NewReader(opts ReaderOptions) (*Reader, error) {
	opts.fill()
	epfd, err := unix.EpollCreate1(unix.EPOLL_CLOEXEC)
	if err != nil {
		return nil, err
	}
	r := &Reader{
		opts: opts, epfd: epfd, buf: make([]byte, 64<<10),
		conns: make(map[int]*readConn), stop: make(chan struct{}), stopped: make(chan struct{}),
	}
	go r.loop()
	return r, nil
}

// Add reads c from now on and hands h each message, in order, and then
// Closed once, after the last message, when the connection ends for any
// reason. Call it right after Attach and never read ws yourself.
func (r *Reader) Add(c *Conn, h ReadHandler) error {
	rc := &readConn{r: r, c: c, h: h, fd: c.fd, lastRead: time.Now()}
	r.mu.Lock()
	defer r.mu.Unlock()
	// The sender may be finishing c already (its socket died before this
	// call): then its descriptor may belong to someone else by now, so it
	// must not be added. Under c.mu, closed and reader are set together
	// with finish's check of them.
	c.mu.Lock()
	closed := c.closed
	if !closed {
		c.reader = r
	}
	c.mu.Unlock()
	if closed {
		return ErrClosed
	}
	if _, taken := r.conns[c.fd]; taken {
		return errors.New("fanout: descriptor already read")
	}
	ev := unix.EpollEvent{Events: unix.EPOLLIN | unix.EPOLLRDHUP, Fd: int32(c.fd)}
	if err := unix.EpollCtl(r.epfd, unix.EPOLL_CTL_ADD, c.fd, &ev); err != nil {
		return err
	}
	r.conns[c.fd] = rc
	return nil
}

// remove stops reading c, before its descriptor is closed (Sender.finish),
// and queues Closed for its handler. Reads happen under r.mu, so after
// this returns no read can reach a descriptor number that is reused.
func (r *Reader) remove(c *Conn) {
	r.mu.Lock()
	rc := r.conns[c.fd]
	if rc == nil || rc.c != c {
		r.mu.Unlock()
		return
	}
	delete(r.conns, c.fd)
	_ = unix.EpollCtl(r.epfd, unix.EPOLL_CTL_DEL, c.fd, nil)
	r.mu.Unlock()
	rc.end()
}

// Close stops the loop; it is safe to call more than once. Close the
// Sender first: it removes its sockets.
func (r *Reader) Close() {
	r.closeOnce.Do(func() {
		close(r.stop)
		<-r.stopped
		_ = unix.Close(r.epfd)
	})
}

func (r *Reader) loop() {
	defer close(r.stopped)
	events := make([]unix.EpollEvent, 256)
	lastSweep := time.Now()
	for {
		select {
		case <-r.stop:
			return
		default:
		}
		n, err := unix.EpollWait(r.epfd, events, 500)
		if err != nil && !errors.Is(err, unix.EINTR) {
			return
		}
		for _, ev := range events[:max(n, 0)] {
			r.readOne(int(ev.Fd))
		}
		if now := time.Now(); now.Sub(lastSweep) >= time.Second {
			r.sweep(now)
			lastSweep = now
		}
	}
}

// readOne reads what fd has, under r.mu, and parses it outside the lock.
func (r *Reader) readOne(fd int) {
	r.mu.Lock()
	rc := r.conns[fd]
	if rc == nil {
		r.mu.Unlock()
		return
	}
	n, err := unix.Read(fd, r.buf)
	r.mu.Unlock()
	switch {
	case errors.Is(err, unix.EAGAIN), errors.Is(err, unix.EINTR):
		return
	case err != nil || n == 0: // an error, or the peer closed its side
		r.drop(rc)
		return
	}
	rc.lastRead = time.Now()
	if err := rc.frames.feed(r.buf[:n], r.opts.Limit, rc); err != nil {
		r.drop(rc)
	}
}

// drop ends a connection the loop found broken, closed, idle or abusive.
// It leaves the epoll set at once, or a closed socket would wake the loop
// on every wait.
func (r *Reader) drop(rc *readConn) {
	r.remove(rc.c)
	rc.c.Close()
}

// sweep drops connections silent for longer than IdleTimeout: anything
// read counts, and the sender pings every connection well within it.
func (r *Reader) sweep(now time.Time) {
	var idle []*readConn
	r.mu.Lock()
	for _, rc := range r.conns {
		if now.Sub(rc.lastRead) > r.opts.IdleTimeout {
			idle = append(idle, rc)
		}
	}
	r.mu.Unlock()
	for _, rc := range idle {
		r.drop(rc)
	}
}

// message queues a copy of a complete message for the handler: payload
// is the loop's buffer, reused by the next read.
func (rc *readConn) message(_ byte, payload []byte) error {
	return rc.queue(inboxItem{payload: append([]byte(nil), payload...)})
}

// control answers pings and closes; anything read already counted as
// alive, pongs included.
func (rc *readConn) control(op byte, payload []byte) error {
	switch op {
	case opPing:
		rc.c.queuePong(append([]byte(nil), payload...))
	case opClose:
		return errClosedByPeer
	}
	return nil
}

var errClosedByPeer = errors.New("fanout: peer closed")

// queue adds it to the inbox and starts a goroutine to hand it over when
// none is running. Commands from one person thus run in order, and only
// people with something waiting hold a goroutine.
func (rc *readConn) queue(it inboxItem) error {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	if rc.ended {
		return nil
	}
	if !it.closed && len(rc.inbox) >= rc.r.opts.MaxWaiting {
		return errTooManyWaiting
	}
	if it.closed {
		rc.ended = true
	}
	rc.inbox = append(rc.inbox, it)
	if !rc.running {
		rc.running = true
		go rc.drain()
	}
	return nil
}

var errTooManyWaiting = errors.New("fanout: too many messages waiting")

func (rc *readConn) end() { _ = rc.queue(inboxItem{closed: true}) }

// drain hands the inbox to the handler, one item at a time, until it is
// empty, then lets its goroutine go.
func (rc *readConn) drain() {
	for {
		rc.mu.Lock()
		if len(rc.inbox) == 0 {
			rc.running = false
			rc.inbox = nil
			rc.mu.Unlock()
			return
		}
		it := rc.inbox[0]
		rc.inbox[0] = inboxItem{}
		rc.inbox = rc.inbox[1:]
		rc.mu.Unlock()
		if it.closed {
			rc.h.Closed()
			continue
		}
		rc.h.Message(it.payload)
	}
}

// fill applies the defaults ReaderOptions documents.
func (o *ReaderOptions) fill() {
	if o.Limit <= 0 {
		o.Limit = 16 << 10
	}
	if o.IdleTimeout <= 0 {
		o.IdleTimeout = time.Minute
	}
	if o.MaxWaiting <= 0 {
		o.MaxWaiting = 64
	}
}
