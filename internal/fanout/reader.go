package fanout

import "time"

// ReadHandler gets what a Reader reads from one connection: each message
// in order, on a goroutine that runs only while messages wait, then
// Closed once, after the last one.
type ReadHandler interface {
	Message(payload []byte)
	Closed()
}

// ReaderOptions tune a Reader. Zero values take the defaults.
type ReaderOptions struct {
	Limit       int           // the longest message, compressed or not (default 16 KB)
	IdleTimeout time.Duration // how long a silent connection is kept (default 60 s)
	MaxWaiting  int           // messages that may wait for one handler (default 64)
}
