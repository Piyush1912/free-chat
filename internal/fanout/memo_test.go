package fanout

import (
	"bytes"
	"compress/flate"
	"io"
	"testing"
)

// inflate undoes one deflated frame's payload (permessage-deflate leaves
// off the sync tail, so it is put back).
func inflate(t *testing.T, payload []byte) []byte {
	t.Helper()
	r := flate.NewReader(io.MultiReader(bytes.NewReader(payload), bytes.NewReader(deflateTail), bytes.NewReader([]byte{1, 0, 0, 0xff, 0xff})))
	out, err := io.ReadAll(r)
	if err != nil && err != io.ErrUnexpectedEOF {
		t.Fatal(err)
	}
	return out
}

// framePayload is the payload of the one text frame in frame (server
// frames are unmasked; lengths up to 64 KB use the 16-bit form).
func framePayload(t *testing.T, frame []byte) []byte {
	t.Helper()
	switch n := frame[1] & 0x7f; {
	case n < 126:
		return frame[2 : 2+int(n)]
	case n == 126:
		return frame[4 : 4+int(frame[2])<<8|int(frame[3])]
	}
	t.Fatal("frame too long for this test")
	return nil
}

// Every listener gets exactly its own batch, however the batches overlap:
// the same messages, one different, the same in another order, or the
// same bytes in a different slice.
func TestMemoNeverMixesBatches(t *testing.T) {
	s := &Sender{opts: Options{Separator: []byte("\n"), MaxBatch: 64 << 10, CompressFrom: 64}, fw: newFrameWriter()}
	lines := roomLines(4)
	copyOf0 := append([]byte(nil), lines[0]...)
	batches := [][][]byte{
		{lines[0], lines[1], lines[2]},
		{lines[0], lines[1], lines[2]}, // a hit
		{lines[0], lines[1], lines[3]}, // one message differs
		{lines[2], lines[1], lines[0]}, // the same, reordered
		{copyOf0, lines[1], lines[2]},  // equal bytes, another slice: made again, still right
		{lines[0], lines[1], lines[2]}, // a hit again
	}
	s.startPass()
	for i, batch := range batches {
		c := &Conn{s: s, deflate: true}
		for _, l := range batch {
			c.out = append(c.out, item{msg: l})
		}
		j, ok := s.encode(c)
		if !ok {
			t.Fatal("no job")
		}
		got := inflate(t, framePayload(t, s.arena[j.start:j.end]))
		if want := bytes.Join(batch, []byte("\n")); !bytes.Equal(got, want) {
			t.Fatalf("listener %d got another batch:\n%s\nwant\n%s", i, got, want)
		}
	}
	if len(s.memo.byHash) != 4 {
		t.Errorf("memo holds %d batches, want 4 (two were hits)", len(s.memo.byHash))
	}
}

// A hash collision with a different batch is caught by the full check.
func TestMemoCollisionIsNotAHit(t *testing.T) {
	s := &Sender{opts: Options{Separator: []byte("\n"), MaxBatch: 64 << 10, CompressFrom: 64}, fw: newFrameWriter()}
	lines := roomLines(3)
	s.startPass()
	first := []item{{msg: lines[0]}, {msg: lines[1]}}
	s.appendBatch(first, len(lines[0])+1+len(lines[1]), true)
	// Pretend lines[2] alone hashes like the first batch.
	other := []item{{msg: lines[2]}}
	if s.sameBatch(s.memo.byHash[batchHash(first, true)], other, true) {
		t.Fatal("a different batch matched")
	}
}

// A frame made compressed is never handed to a listener that did not
// agree to compression, or the other way round.
func TestMemoKeepsDeflatedAndPlainApart(t *testing.T) {
	s := &Sender{opts: Options{Separator: []byte("\n"), MaxBatch: 64 << 10, CompressFrom: 64}, fw: newFrameWriter()}
	lines := roomLines(3)
	items := []item{{msg: lines[0]}, {msg: lines[1]}, {msg: lines[2]}}
	size := len(lines[0]) + len(lines[1]) + len(lines[2]) + 2
	s.startPass()
	a1, b1 := s.batchFrame(items, size, true)
	a2, b2 := s.batchFrame(items, size, false)
	if a1 == a2 {
		t.Fatal("a plain listener got the compressed frame")
	}
	if s.arena[a1]&0x40 == 0 || s.arena[a2]&0x40 != 0 {
		t.Fatalf("compression bits: %x %x", s.arena[a1], s.arena[a2])
	}
	if a3, b3 := s.batchFrame(items, size, true); a3 != a1 || b3 != b1 {
		t.Fatal("the same compressed batch was made twice")
	}
	_ = b2
}
