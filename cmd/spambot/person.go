package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/v3danth/free-chat/internal/botclient"
)

// frame is one server frame, decoded loosely: the spam bot only reads a
// few fields of a few types.
type frame map[string]any

func (f frame) kind() string         { s, _ := f["type"].(string); return s }
func (f frame) text(k string) string { s, _ := f[k].(string); return s }
func (f frame) id(k string) uint64 {
	n, _ := f[k].(float64)
	return uint64(n)
}

// person is one connected guest that keeps every frame it receives, so a
// tactic can later ask what reached them.
type person struct {
	id    uint64
	name  string
	token string
	conn  *websocket.Conn

	mu     sync.Mutex
	frames []frame
	closed chan struct{}
}

// signUp makes a guest from clientIP (the server must run with
// BEHIND_PROXY=true to believe it), connects, and joins the main room.
func signUp(ctx context.Context, server, clientIP, name string) (*person, error) {
	token, err := botclient.SignUpFrom(ctx, server, clientIP, botclient.Guest{Name: name, Gender: "male", Age: 27})
	if err != nil {
		return nil, err
	}
	return connect(ctx, server, token, name)
}

// connect opens a socket for token and waits for hello.
func connect(ctx context.Context, server, token, name string) (*person, error) {
	addr, err := botclient.SocketURL(server, token)
	if err != nil {
		return nil, err
	}
	conn, _, err := websocket.DefaultDialer.DialContext(ctx, addr, nil)
	if err != nil {
		return nil, fmt.Errorf("connect %s: %w", name, err)
	}
	p := &person{name: name, token: token, conn: conn, closed: make(chan struct{})}
	go p.read()
	hello, err := p.waitFor(ctx, "hello", func(frame) bool { return true })
	if err != nil {
		p.close()
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	you, _ := hello["you"].(map[string]any)
	p.id = frame(you).id("id")
	p.send(frame{"type": "join", "room_id": 1})
	return p, nil
}

// read keeps every frame until the socket closes. One message may carry
// several frames, one per line.
func (p *person) read() {
	defer close(p.closed)
	for {
		_, msg, err := p.conn.ReadMessage()
		if err != nil {
			return
		}
		for line := range bytes.SplitSeq(msg, []byte{'\n'}) {
			var f frame
			if json.Unmarshal(botclient.ExpandLine(line), &f) == nil {
				p.mu.Lock()
				p.frames = append(p.frames, f)
				p.mu.Unlock()
			}
		}
	}
}

func (p *person) send(f frame) {
	_ = p.conn.WriteJSON(f)
}

func (p *person) close() { _ = p.conn.Close() }

// mark is where frames received from now on start.
func (p *person) mark() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.frames)
}

// since is every frame received after mark that matches.
func (p *person) since(mark int, match func(frame) bool) []frame {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []frame
	for _, f := range p.frames[mark:] {
		if match(f) {
			out = append(out, f)
		}
	}
	return out
}

// waitFor waits up to 10 seconds for a frame of kind that matches.
func (p *person) waitFor(ctx context.Context, kind string, match func(frame) bool) (frame, error) {
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if got := p.since(0, func(f frame) bool { return f.kind() == kind && match(f) }); len(got) > 0 {
			return got[0], nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-p.closed:
			return nil, fmt.Errorf("socket closed before %s", kind)
		case <-time.After(50 * time.Millisecond):
		}
	}
	return nil, fmt.Errorf("no %s frame in 10s", kind)
}
