package fanout

import (
	"bytes"
	"testing"
)

// roomLines are n room lines of about 120 bytes, built once and shared by
// every listener, as the chat hub delivers them.
func roomLines(n int) [][]byte {
	lines := make([][]byte, n)
	for i := range lines {
		lines[i] = append([]byte(`{"type":"chat","room_id":1,"id":`), bytes.Repeat([]byte{'7'}, 10)...)
		lines[i] = append(lines[i], []byte(`,"sender_id":42,"name":"ravi","content":"anyone around tonight, line `+string(rune('a'+i%26))+`"}`)...)
	}
	return lines
}

// BenchmarkEncodeSharedBatch is one pass to conns listeners that all hold
// the same 30 shared lines (about 3 KB, so it is deflated): a busy room.
func BenchmarkEncodeSharedBatch(b *testing.B) {
	const conns = 2000
	s := &Sender{opts: Options{Separator: []byte("\n"), MaxBatch: 64 << 10, CompressFrom: 2 << 10}, fw: newFrameWriter()}
	lines := roomLines(30)
	cs := make([]*Conn, conns)
	for i := range cs {
		cs[i] = &Conn{s: s, deflate: true}
	}
	for b.Loop() {
		s.arena = s.arena[:0]
		s.startPass()
		for _, c := range cs {
			for _, l := range lines {
				c.out = append(c.out, item{msg: l})
			}
			s.encode(c)
		}
	}
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*conns), "ns/conn")
}

// fanoutPass runs one pass's encoding, as Sender.pass does, without the
// sockets: the work that grows with listeners.
func fanoutPass(s *Sender) {
	s.mu.Lock()
	dirty, topics := s.dirty, s.topics
	s.dirty, s.topics = nil, nil
	s.mu.Unlock()
	s.encodePass(dirty, topics)
	for _, t := range topics {
		t.trim()
	}
}

// BenchmarkRoomFanout is ten room lines reaching 2,000 listeners in one
// pass: queued on every listener (as the hub did), or published once to
// the room's topic.
func BenchmarkRoomFanout(b *testing.B) {
	const conns = 2000
	lines := roomLines(10)
	setup := func() (*Sender, []*Conn) {
		s := &Sender{opts: Options{Separator: []byte("\n"), MaxBatch: 64 << 10, CompressFrom: 2 << 10, MaxQueue: 1 << 20}, fw: newFrameWriter()}
		cs := make([]*Conn, conns)
		for i := range cs {
			cs[i] = &Conn{s: s, deflate: true}
		}
		return s, cs
	}
	b.Run("queue-each", func(b *testing.B) {
		s, cs := setup()
		for b.Loop() {
			for _, l := range lines {
				for _, c := range cs {
					c.Send(l)
				}
			}
			fanoutPass(s)
		}
		b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*conns), "ns/listener")
	})
	b.Run("topic", func(b *testing.B) {
		s, cs := setup()
		room := s.NewTopic()
		for _, c := range cs {
			room.Subscribe(c)
		}
		for b.Loop() {
			for _, l := range lines {
				room.Publish(l, nil)
			}
			fanoutPass(s)
		}
		b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*conns), "ns/listener")
	})
}
