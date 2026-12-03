//go:build !linux

package fanout

import "errors"

// Reader needs epoll; elsewhere NewReader fails and callers keep a reader
// goroutine per connection.
type Reader struct{}

func NewReader(ReaderOptions) (*Reader, error) {
	return nil, errors.New("fanout: epoll reads need Linux")
}

func (*Reader) Add(*Conn, ReadHandler) error { return errors.New("fanout: epoll reads need Linux") }
func (*Reader) Close()                       {}
func (*Reader) remove(*Conn)                 {}
