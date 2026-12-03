// Package fanout writes WebSocket messages to thousands of connections
// from one goroutine. It replaces a writer goroutine, a channel and a
// timer per connection, which at a few thousand listeners are most of a
// chat server's CPU and memory. Each pass sends every connection's waiting
// messages with one non-blocking write per socket, or, experimentally, in
// one io_uring call (package gouring); see Mode.
//
// Reads stay with gorilla/websocket: Attach a connection after the upgrade,
// keep calling ReadMessage on it as usual, and call Conn.Send instead of
// WriteMessage. Pings, pongs and close frames go through the sender, so
// nothing else writes to the socket while a frame is half sent.
//
// It works on every Unix; the io_uring mode needs Linux 5.11 or newer.
package fanout

import (
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/gorilla/websocket"
)

// Errors a connection can be dropped with (see Options.OnDrop).
var (
	ErrTooSlow = errors.New("fanout: the client is not reading fast enough")
	ErrClosed  = errors.New("fanout: the sender is closed")
)

// Options tunes a Sender. The zero value works.
type Options struct {
	// Mode picks plain writes or io_uring; the zero value, Auto, is the
	// recommended one (plain writes today).
	Mode Mode
	// Window is the shortest gap between two passes. Messages that arrive
	// meanwhile leave together, so a busy server costs each connection a
	// fixed number of sends a second; after a quiet spell a pass goes at
	// once. It is asked before every pass, so it can grow with load. Nil
	// means 40 ms.
	Window func() time.Duration
	// Separator joins messages waiting for one connection into a single
	// WebSocket message (Drift uses "\n" between JSON frames). Nil sends
	// each as its own WebSocket message.
	Separator []byte
	// MaxBatch caps one joined message in bytes. Zero means 64 KiB.
	MaxBatch int
	// MaxQueue is how many messages may wait for one connection before it
	// is dropped as too slow. Zero means 256.
	MaxQueue int
	// MaxPending is how many encoded bytes the kernel may refuse to take
	// for one connection before it is dropped as too slow. Zero means 8 MiB.
	MaxPending int
	// CompressFrom is the smallest message deflated for a client that
	// agreed to permessage-deflate. Zero means 2 KiB; negative never.
	CompressFrom int
	// PingEvery sends each connection a ping. Zero means 54 s (90% of
	// gorilla's usual 60 s read deadline); negative never.
	PingEvery time.Duration
	// CloseWait is how long a closing connection may take to accept its
	// last bytes and close frame. Zero means 10 s.
	CloseWait time.Duration
	// OnDrop, if set, is told why a connection was dropped (ErrTooSlow or
	// a send error). It runs on the sender goroutine; keep it short.
	OnDrop func(c *Conn, reason error)
}

func (o *Options) fill() {
	if o.Window == nil {
		o.Window = func() time.Duration { return 40 * time.Millisecond }
	}
	if o.MaxBatch <= 0 {
		o.MaxBatch = 64 << 10
	}
	if o.MaxQueue <= 0 {
		o.MaxQueue = 256
	}
	if o.MaxPending <= 0 {
		o.MaxPending = 8 << 20
	}
	if o.CompressFrom == 0 {
		o.CompressFrom = 2 << 10
	}
	if o.PingEvery == 0 {
		o.PingEvery = 54 * time.Second
	}
	if o.CloseWait <= 0 {
		o.CloseWait = 10 * time.Second
	}
}

// Stats are counts since New.
type Stats struct {
	Passes   int64 // passes that sent something
	Sends    int64 // socket sends
	Backlogs int64 // sends the kernel took only part of, or none
	Drops    int64 // connections dropped (too slow or a send error)
}

// ringEntries is how many sends one io_uring call carries; a pass with
// more connections submits in several calls.
const ringEntries = 4096

// Sender owns the ring and the goroutine that writes every attached
// connection.
//
// Lock order: Conn.mu, then Sender.mu. The sender goroutine never holds
// Sender.mu while taking a Conn's.
type Sender struct {
	opts Options
	ring backend
	fw   *frameWriter

	mu    sync.Mutex
	dirty []*Conn
	conns map[*Conn]struct{}
	dead  bool

	wake, hurry   chan struct{}
	stop, stopped chan struct{}
	once          sync.Once

	passes, sends, backlogs, drops atomic.Int64
	// passStart is when the running pass began (0 between passes) and
	// lastPass how long the previous one took, both in nanoseconds, for Lag.
	passStart, lastPass atomic.Int64

	// Owned by the sender goroutine.
	arena   []byte
	jobs    []job
	results []result
	memo    batchMemo // batch frames made this pass (memo.go)
}

// Conn is one attached WebSocket connection.
type Conn struct {
	s  *Sender
	ws *websocket.Conn

	mu      sync.Mutex
	closed  bool
	out     []item
	queued  bool // on the sender's next pass
	pingDue bool
	pong    []byte

	// Owned by the sender goroutine.
	fd      int
	deflate bool
	pending []byte
	spare   []item
	gone    bool
	closeBy time.Time
}

type job struct {
	c          *Conn
	start, end int
	own        bool // send c.pending in place
	closing    bool // the close frame is in this send
}

type result struct {
	res  int32
	done bool
}

// New starts a sender. Auto and Writes work on every Unix; Ring fails
// where io_uring is missing or too old.
func New(opts Options) (*Sender, error) {
	opts.fill()
	r, err := newBackend(opts.Mode, ringEntries)
	if err != nil {
		return nil, err
	}
	s := &Sender{
		opts: opts, ring: r, fw: newFrameWriter(),
		conns: make(map[*Conn]struct{}),
		wake:  make(chan struct{}, 1), hurry: make(chan struct{}, 1),
		stop: make(chan struct{}), stopped: make(chan struct{}),
	}
	go s.run()
	return s, nil
}

// Lag is how far behind the sender is: how long the pass now running has
// taken so far, or how long the last one took. Passes are short while the
// core keeps up (well under the window); a long one means every socket is
// waiting. A server can stop admitting new connections while it is high,
// rather than let everyone fall behind and be dropped together.
func (s *Sender) Lag() time.Duration {
	if start := s.passStart.Load(); start != 0 {
		return max(time.Duration(time.Now().UnixNano()-start), time.Duration(s.lastPass.Load()))
	}
	return time.Duration(s.lastPass.Load())
}

// Stats reports counts since New.
func (s *Sender) Stats() Stats {
	return Stats{Passes: s.passes.Load(), Sends: s.sends.Load(), Backlogs: s.backlogs.Load(), Drops: s.drops.Load()}
}

// Attach hands ws's writes to the sender. Call it right after the upgrade,
// before anything is written, and never write to ws yourself afterwards;
// keep reading as usual. deflate says whether the client agreed to
// permessage-deflate (OffersDeflate on the upgrade request, when the
// Upgrader has EnableCompression). It fails for a connection without a
// file descriptor (TLS terminated in Go) or after the sender failed.
//
// A protocol error on the read side still makes gorilla write a close
// frame itself; that can only garble the closing connection of the client
// that broke the protocol.
func (s *Sender) Attach(ws *websocket.Conn, deflate bool) (*Conn, error) {
	sc, ok := ws.UnderlyingConn().(syscall.Conn)
	if !ok {
		return nil, errors.New("fanout: connection has no file descriptor")
	}
	raw, err := sc.SyscallConn()
	if err != nil {
		return nil, fmt.Errorf("fanout: %w", err)
	}
	fd := -1
	if err := raw.Control(func(f uintptr) { fd = int(f) }); err != nil || fd < 0 {
		return nil, fmt.Errorf("fanout: read descriptor: %v", err)
	}
	c := &Conn{s: s, ws: ws, fd: fd, deflate: deflate}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dead {
		return nil, ErrClosed
	}
	ws.SetCloseHandler(func(int, string) error { c.Close(); return nil })
	ws.SetPingHandler(func(data string) error { c.queuePong([]byte(data)); return nil })
	s.conns[c] = struct{}{}
	return c, nil
}

// item is one queued message: plain bytes, or a Prepared one whose frames
// are shared with every connection it goes to.
type item struct {
	msg  []byte
	prep *Prepared
}

// Prepared is a message that goes to many connections and is encoded once,
// in each form a connection may need (compressed or not), however many get
// it: a server's welcome that lists everyone online is the same for every
// newcomer, and compressing it for each one was most of the CPU while a
// crowd joined. The frames are built on the sender goroutine the first time
// a connection needs each form.
type Prepared struct {
	msg            []byte
	plain, deflate []byte
}

// NewPrepared wraps msg (one text message), which must not change after.
func NewPrepared(msg []byte) *Prepared { return &Prepared{msg: msg} }

// frame is p's frame in the form deflate asks for, built once.
func (p *Prepared) frame(fw *frameWriter, deflate bool, compressFrom int) []byte {
	f := &p.plain
	if deflate && compressFrom >= 0 && len(p.msg) >= compressFrom {
		f = &p.deflate
	} else {
		deflate = false
	}
	if *f == nil {
		*f = fw.appendFrame(nil, opText, p.msg, deflate, compressFrom)
	}
	return *f
}

// Send queues msg (one text message) without blocking. The caller must not
// change msg afterwards; the same slice may go to many connections. It
// reports false when the connection is closed or was just dropped for
// having MaxQueue messages waiting.
func (c *Conn) Send(msg []byte) bool { return c.queue(item{msg: msg}) }

// SendPrepared queues p like Send, sharing its encoded frames with every
// other connection it goes to. It is never joined with other messages.
func (c *Conn) SendPrepared(p *Prepared) bool { return c.queue(item{prep: p}) }

func (c *Conn) queue(it item) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return false
	}
	if len(c.out) >= c.s.opts.MaxQueue {
		c.s.drops.Add(1)
		c.closeLocked()
		return false
	}
	c.out = append(c.out, it)
	c.markDirtyLocked()
	if len(c.out) == c.s.opts.MaxQueue/2 {
		c.s.signal(c.s.hurry) // a burst: do not wait out the window
	}
	return true
}

// Close sends what is queued and a close frame, then closes the socket;
// the read side then ends. It is safe to call more than once.
func (c *Conn) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closeLocked()
}

func (c *Conn) closeLocked() {
	if !c.closed {
		c.closed = true
		c.markDirtyLocked()
	}
}

func (c *Conn) markDirtyLocked() {
	if c.queued {
		return
	}
	c.queued = true
	s := c.s
	s.mu.Lock()
	s.dirty = append(s.dirty, c)
	s.mu.Unlock()
	s.signal(s.wake)
}

func (c *Conn) queuePong(data []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.closed {
		c.pong = data
		c.markDirtyLocked()
	}
}

func (s *Sender) signal(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

func (s *Sender) run() {
	defer close(s.stopped)
	var pings <-chan time.Time
	if s.opts.PingEvery > 0 {
		t := time.NewTicker(s.opts.PingEvery)
		defer t.Stop()
		pings = t.C
	}
	wait := time.NewTimer(0)
	<-wait.C
	var last time.Time
	for {
		select {
		case <-s.stop:
			s.drain()
			return
		case <-pings:
			s.duePings()
		case <-s.wake:
		}
		if d := s.opts.Window() - time.Since(last); d > 0 {
			wait.Reset(d)
			select {
			case <-wait.C:
			case <-s.hurry:
				wait.Stop()
			case <-s.stop:
				wait.Stop()
				s.drain()
				return
			}
		}
		last = time.Now()
		s.pass()
	}
}

// Close sends what every connection has queued (at most CloseWait), then
// closes every socket and the ring, and waits for that. Close each Conn
// first to send close frames.
func (s *Sender) Close() {
	s.once.Do(func() { close(s.stop) })
	<-s.stopped
}

func (s *Sender) drain() {
	deadline := time.Now().Add(s.opts.CloseWait)
	for time.Now().Before(deadline) {
		s.mu.Lock()
		idle := len(s.dirty) == 0
		s.mu.Unlock()
		if idle {
			break
		}
		s.pass()
		time.Sleep(time.Millisecond)
	}
	s.retire(nil)
}

func (s *Sender) duePings() {
	s.mu.Lock()
	conns := make([]*Conn, 0, len(s.conns))
	for c := range s.conns {
		conns = append(conns, c)
	}
	s.mu.Unlock()
	for _, c := range conns {
		c.mu.Lock()
		if !c.closed {
			c.pingDue = true
			c.markDirtyLocked()
		}
		c.mu.Unlock()
	}
}

// pass encodes every dirty connection's frames into one arena and sends
// them, ringEntries at a time.
func (s *Sender) pass() {
	s.mu.Lock()
	dirty, dead := s.dirty, s.dead
	s.dirty = nil
	s.mu.Unlock()
	if dead || len(dirty) == 0 {
		return
	}
	start := time.Now().UnixNano()
	s.passStart.Store(start)
	defer func() {
		s.lastPass.Store(time.Now().UnixNano() - start)
		s.passStart.Store(0)
	}()
	s.passes.Add(1)
	s.arena, s.jobs = s.arena[:0], s.jobs[:0]
	s.startPass()
	for _, c := range dirty {
		if j, ok := s.encode(c); ok {
			s.jobs = append(s.jobs, j)
		}
	}
	for i := 0; i < len(s.jobs); {
		n := min(len(s.jobs)-i, ringEntries)
		if !s.submit(s.jobs[i : i+n]) {
			return // retired; the arena may still be in the kernel's hands
		}
		i += n
	}
	if cap(s.arena) > 64<<20 {
		s.arena = nil // one huge pass should not pin its memory for good
	}
}

// encode prepares c's send. A connection still holding bytes the kernel
// did not take sends those first, from its own buffer; its new messages
// wait, since they cannot go before the rest of a frame, and copying a
// backlog through the arena every pass would cost more than the send.
func (s *Sender) encode(c *Conn) (job, bool) {
	if c.gone {
		return job{}, false
	}
	c.mu.Lock()
	closing := c.closed
	if closing && c.closeBy.IsZero() {
		c.closeBy = time.Now().Add(s.opts.CloseWait)
	}
	if len(c.pending) > 0 {
		c.queued = false
		c.mu.Unlock()
		return job{c: c, own: true}, true
	}
	items, ping, pong := c.out, c.pingDue, c.pong
	c.out, c.pingDue, c.pong, c.queued = c.spare[:0], false, nil, false
	c.mu.Unlock()

	start := len(s.arena)
	for i := 0; i < len(items); {
		if p := items[i].prep; p != nil {
			s.arena = append(s.arena, p.frame(s.fw, c.deflate, s.opts.CompressFrom)...)
			i++
			continue
		}
		n, size := s.span(items[i:])
		if c.deflate && s.opts.CompressFrom >= 0 && size >= s.opts.CompressFrom {
			s.appendBatch(items[i:i+n], size)
		} else {
			s.arena = s.fw.appendFrame(s.arena, opText, s.joined(items[i:i+n], size), c.deflate, s.opts.CompressFrom)
		}
		i += n
	}
	clear(items)
	c.spare = items
	if pong != nil {
		s.arena = s.fw.appendFrame(s.arena, opPong, pong, false, -1)
	}
	if ping {
		s.arena = s.fw.appendFrame(s.arena, opPing, nil, false, -1)
	}
	if closing {
		s.arena = s.fw.appendFrame(s.arena, opClose, nil, false, -1)
	}
	return job{c: c, start: start, end: len(s.arena), closing: closing}, true
}

// span is how many plain messages from the front of items go out as one
// message, and its size once joined with the separator: up to MaxBatch
// bytes (at least one), stopping at a Prepared one.
func (s *Sender) span(items []item) (n, size int) {
	sep, limit := s.opts.Separator, s.opts.MaxBatch
	size, n = len(items[0].msg), 1
	if sep == nil || size >= limit {
		return n, size
	}
	for n < len(items) && items[n].prep == nil && size+len(sep)+len(items[n].msg) <= limit {
		size += len(sep) + len(items[n].msg)
		n++
	}
	return n, size
}

// joined is items joined with the separator, size bytes (from span). One
// message goes as it is, uncopied.
func (s *Sender) joined(items []item, size int) []byte {
	if len(items) == 1 {
		return items[0].msg
	}
	msg := make([]byte, 0, size)
	for i, it := range items {
		if i > 0 {
			msg = append(msg, s.opts.Separator...)
		}
		msg = append(msg, it.msg...)
	}
	return msg
}

func (s *Sender) buf(j job) []byte {
	if j.own {
		return j.c.pending
	}
	return s.arena[j.start:j.end]
}

// submit sends jobs in one io_uring call and settles each. It reports
// false when the ring failed; the sender is then retired for good, since
// the kernel may still hold sends that point into the arena.
func (s *Sender) submit(jobs []job) bool {
	queued := uint32(0)
	for i, j := range jobs {
		b := s.buf(j)
		if len(b) == 0 {
			continue
		}
		if err := s.ring.Send(j.c.fd, b, uint64(i)); err != nil {
			s.retire(fmt.Errorf("queue send: %w", err)) // cannot happen: a batch fits the ring
			return false
		}
		queued++
	}
	s.sends.Add(int64(queued))
	s.results = s.results[:0]
	for range jobs {
		s.results = append(s.results, result{})
	}
	record := func(tag uint64, res int32) {
		if tag < uint64(len(s.results)) {
			s.results[tag] = result{res: res, done: true}
		}
	}
	if queued > 0 {
		if err := s.ring.Submit(queued, record); err != nil {
			s.retire(err)
			return false
		}
		s.ring.Reap(record)
	}
	for i, j := range jobs {
		r := s.results[i]
		if len(s.buf(j)) == 0 {
			r = result{done: true}
		}
		if !r.done {
			s.retire(errors.New("a send never completed"))
			return false
		}
		s.settle(j, r.res)
	}
	return true
}

// settle keeps what the kernel did not take for a later pass, and closes a
// closing connection once everything is out or CloseWait has passed.
func (s *Sender) settle(j job, res int32) {
	c, sent := j.c, s.buf(j)
	if res < 0 && res != -int32(syscall.EAGAIN) {
		s.drop(c, fmt.Errorf("fanout: send: %w", syscall.Errno(-res)))
		return
	}
	took := max(int(res), 0)
	if took < len(sent) {
		s.backlogs.Add(1)
	}
	switch {
	case j.own:
		c.pending = c.pending[took:] // in place: no copy
	case took < len(sent):
		c.pending = append([]byte(nil), sent[took:]...) // one copy, out of the arena
	}
	if len(c.pending) == 0 {
		c.pending = nil
	}
	c.mu.Lock()
	closing := c.closed
	more := len(c.out) > 0 || c.pingDue || c.pong != nil // waited behind a backlog
	c.mu.Unlock()
	switch {
	case len(c.pending) > s.opts.MaxPending:
		s.drop(c, ErrTooSlow)
	case closing && (j.closing && c.pending == nil || !c.closeBy.IsZero() && time.Now().After(c.closeBy)):
		// All out, close frame included; or the client stopped reading. A
		// connection closed while this pass sent its earlier frames has no
		// deadline yet: the next pass sends its close frame and sets one.
		s.finish(c)
	case c.pending != nil || closing || more:
		c.mu.Lock()
		c.markDirtyLocked()
		c.mu.Unlock()
	}
}

func (s *Sender) drop(c *Conn, why error) {
	s.drops.Add(1)
	if s.opts.OnDrop != nil {
		s.opts.OnDrop(c, why)
	}
	s.finish(c)
}

// finish closes c's socket after its last send, and only then: closing it
// while a send is queued could hand the descriptor to a new connection.
func (s *Sender) finish(c *Conn) {
	c.Close()
	c.gone, c.pending = true, nil
	_ = c.ws.Close()
	s.mu.Lock()
	delete(s.conns, c)
	s.mu.Unlock()
}

// retire ends the sender for good: on Close (why is nil) or after an error
// that may leave sends in the kernel. Every socket on it is closed.
func (s *Sender) retire(why error) {
	s.mu.Lock()
	if s.dead {
		s.mu.Unlock()
		return
	}
	s.dead = true
	conns := make([]*Conn, 0, len(s.conns))
	for c := range s.conns {
		conns = append(conns, c)
	}
	s.mu.Unlock()
	if why != nil {
		slog.Error("fanout: ring failed; its connections are closed", "err", why, "connections", len(conns))
	}
	for _, c := range conns {
		s.finish(c)
	}
	_ = s.ring.Close()
}
