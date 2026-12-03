//go:build linux

package fanout

import (
	"bytes"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// collector is a ReadHandler that keeps what it gets, slowly when slow is
// set, to let messages pile up.
type collector struct {
	mu     sync.Mutex
	got    []string
	closed chan struct{}
	slow   time.Duration
}

func newCollector() *collector { return &collector{closed: make(chan struct{})} }

func (c *collector) Message(p []byte) {
	time.Sleep(c.slow)
	c.mu.Lock()
	c.got = append(c.got, string(p))
	c.mu.Unlock()
}

func (c *collector) Closed() { close(c.closed) }

func (c *collector) lines() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.got...)
}

func (c *collector) waitFor(t *testing.T, n int) []string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if got := c.lines(); len(got) >= n {
			return got
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("got %d messages, want %d", len(c.lines()), n)
	return nil
}

func (c *collector) waitClosed(t *testing.T) {
	t.Helper()
	select {
	case <-c.closed:
	case <-time.After(5 * time.Second):
		t.Fatal("Closed never came")
	}
}

// readerConn dials srv with compression on or off and puts the server's
// side on an epoll Reader.
func readerConn(t *testing.T, srv *server, r *Reader, compress bool, col *collector) (*websocket.Conn, *collector) {
	t.Helper()
	ws, c := srv.dial(t, compress)
	if err := r.Add(c, col); err != nil {
		t.Fatal(err)
	}
	return ws, col
}

// readerServer is a sender test server whose connections are read by a
// Reader, not by the test server's own read loop.
func readerServer(t *testing.T, opts ReaderOptions) (*server, *Reader) {
	t.Helper()
	srv := newServer(t, Options{Mode: Writes, Separator: []byte("\n"), Window: func() time.Duration { return 10 * time.Millisecond }})
	srv.noReads.Store(true)
	r, err := NewReader(opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	return srv, r
}

func TestReaderMessagesInOrder(t *testing.T) {
	srv, r := readerServer(t, ReaderOptions{})
	for _, compress := range []bool{false, true} {
		ws, col := readerConn(t, srv, r, compress, newCollector())
		want := []string{"one", strings.Repeat("a long line ", 300), "three"}
		for _, m := range want {
			if err := ws.WriteMessage(websocket.TextMessage, []byte(m)); err != nil {
				t.Fatal(err)
			}
		}
		if got := col.waitFor(t, 3); strings.Join(got, "|") != strings.Join(want, "|") {
			t.Fatalf("compress=%v: got %q", compress, got)
		}
	}
}

func TestReaderAnswersPingAndClose(t *testing.T) {
	srv, r := readerServer(t, ReaderOptions{})
	ws, col := readerConn(t, srv, r, false, newCollector())
	pong := make(chan string, 1)
	ws.SetPongHandler(func(s string) error { pong <- s; return nil })
	go func() {
		for { // reading on the client side lets its pong handler run
			if _, _, err := ws.ReadMessage(); err != nil {
				return
			}
		}
	}()
	if err := ws.WriteControl(websocket.PingMessage, []byte("hi"), time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	select {
	case s := <-pong:
		if s != "hi" {
			t.Fatalf("pong %q", s)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no pong")
	}
	if err := ws.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	col.waitClosed(t)
}

func TestReaderDropsSilentConnections(t *testing.T) {
	srv, r := readerServer(t, ReaderOptions{IdleTimeout: 1500 * time.Millisecond})
	_, col := readerConn(t, srv, r, false, newCollector())
	col.waitClosed(t)
}

func TestReaderClosesAFlood(t *testing.T) {
	srv, r := readerServer(t, ReaderOptions{MaxWaiting: 4})
	slow := newCollector()
	slow.slow = 100 * time.Millisecond
	ws, col := readerConn(t, srv, r, false, slow)
	for i := range 50 {
		if err := ws.WriteMessage(websocket.TextMessage, []byte{byte('a' + i%26)}); err != nil {
			break // the server may close while we write
		}
	}
	col.waitClosed(t)
	if n := len(col.lines()); n > 10 {
		t.Fatalf("%d messages handled from a flood with 4 allowed to wait", n)
	}
}

// After the sender finishes a connection, the reader no longer holds its
// descriptor, so a new connection that reuses the number is read as
// itself.
func TestReaderForgetsFinishedConnections(t *testing.T) {
	srv, r := readerServer(t, ReaderOptions{})
	ws, col := readerConn(t, srv, r, false, newCollector())
	_ = ws.Close()
	col.waitClosed(t)
	r.mu.Lock()
	n := len(r.conns)
	r.mu.Unlock()
	if n != 0 {
		t.Fatalf("reader still holds %d connections", n)
	}
	ws2, col2 := readerConn(t, srv, r, false, newCollector())
	if err := ws2.WriteMessage(websocket.TextMessage, []byte("fresh")); err != nil {
		t.Fatal(err)
	}
	if got := col2.waitFor(t, 1); !bytes.Equal([]byte(got[0]), []byte("fresh")) {
		t.Fatalf("got %q", got)
	}
}
