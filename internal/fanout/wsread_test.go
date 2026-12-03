package fanout

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"fmt"
	"testing"
)

// clientFrame is one frame as a browser sends it: masked with key.
func clientFrame(op byte, fin, rsv1 bool, payload []byte, key [4]byte) []byte {
	b0 := op
	if fin {
		b0 |= 0x80
	}
	if rsv1 {
		b0 |= 0x40
	}
	out := []byte{b0}
	switch n := len(payload); {
	case n < 126:
		out = append(out, 0x80|byte(n))
	case n <= 0xFFFF:
		out = append(out, 0x80|126)
		out = binary.BigEndian.AppendUint16(out, uint16(n))
	default:
		out = append(out, 0x80|127)
		out = binary.BigEndian.AppendUint64(out, uint64(n))
	}
	out = append(out, key[:]...)
	start := len(out)
	out = append(out, payload...)
	for i := range payload {
		out[start+i] ^= key[i&3]
	}
	return out
}

// compressed is payload deflated as permessage-deflate sends it.
func compressed(t testing.TB, payload []byte) []byte {
	var buf bytes.Buffer
	w, _ := flate.NewWriter(&buf, 1)
	if _, err := w.Write(payload); err != nil {
		t.Fatal(err)
	}
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
	return bytes.TrimSuffix(buf.Bytes(), deflateTail)
}

// recorder keeps what a frameReader delivered, as text.
type recorder struct{ got []string }

func (r *recorder) message(op byte, p []byte) error {
	r.got = append(r.got, fmt.Sprintf("msg%d:%s", op, p))
	return nil
}

func (r *recorder) control(op byte, p []byte) error {
	r.got = append(r.got, fmt.Sprintf("ctl%d:%s", op, p))
	return nil
}

var key = [4]byte{0x12, 0x34, 0x56, 0x78}

// A stream of frames gives the same messages however the reads split it:
// at every byte, and one byte at a time.
func TestFrameReaderAnySplit(t *testing.T) {
	long := bytes.Repeat([]byte("a fairly long line "), 20)
	stream := bytes.Join([][]byte{
		clientFrame(opText, true, false, []byte(`{"type":"chat"}`), key),
		clientFrame(opText, false, false, []byte("frag"), key),
		clientFrame(opPing, true, false, []byte("are you there"), key),
		clientFrame(opContinuation, true, false, []byte("mented"), key),
		clientFrame(opText, true, true, compressed(t, long), key),
		clientFrame(opText, true, false, long, key), // 16-bit length
		clientFrame(opClose, true, false, []byte{3, 232}, key),
	}, nil)
	want := []string{`msg1:{"type":"chat"}`, "ctl9:are you there", "msg1:fragmented", "msg1:" + string(long), "msg1:" + string(long), "ctl8:\x03\xe8"}
	check := func(name string, chunks [][]byte) {
		var r frameReader
		var rec recorder
		for _, c := range chunks {
			if err := r.feed(append([]byte(nil), c...), 4096, &rec); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
		}
		if fmt.Sprint(rec.got) != fmt.Sprint(want) {
			t.Fatalf("%s:\n got %q\nwant %q", name, rec.got, want)
		}
		if r.partial != nil || r.msg != nil {
			t.Fatalf("%s: held %d + %d bytes after the last frame", name, len(r.partial), len(r.msg))
		}
	}
	check("whole", [][]byte{stream})
	for at := 1; at < len(stream); at++ {
		check(fmt.Sprintf("split at %d", at), [][]byte{stream[:at], stream[at:]})
	}
	var bytesOneByOne [][]byte
	for i := range stream {
		bytesOneByOne = append(bytesOneByOne, stream[i:i+1])
	}
	check("byte by byte", bytesOneByOne)
}

func TestFrameReaderRefusesBadFrames(t *testing.T) {
	unmasked := clientFrame(opText, true, false, []byte("hi"), key)
	unmasked[1] &^= 0x80
	for _, tc := range []struct {
		name  string
		frame []byte
		want  error
	}{
		{"not masked", unmasked, errProtocol},
		{"reserved bit", append([]byte{0x80 | 0x20 | opText}, clientFrame(opText, true, false, []byte("x"), key)[1:]...), errProtocol},
		{"long ping", clientFrame(opPing, true, false, bytes.Repeat([]byte("p"), 126), key), errProtocol},
		{"fragmented ping", clientFrame(opPing, false, false, []byte("p"), key), errProtocol},
		{"continuation of nothing", clientFrame(opContinuation, true, false, []byte("x"), key), errProtocol},
		{"unknown opcode", clientFrame(0x3, true, false, []byte("x"), key), errProtocol},
		{"too long", clientFrame(opText, true, false, bytes.Repeat([]byte("x"), 101), key), errTooLong},
		{"too long once inflated", clientFrame(opText, true, true, compressed(t, bytes.Repeat([]byte("x"), 5000)), key), errTooLong},
		{"too long in fragments", append(clientFrame(opText, false, false, bytes.Repeat([]byte("x"), 60), key), clientFrame(opContinuation, true, false, bytes.Repeat([]byte("x"), 60), key)...), errTooLong},
		{"new message mid-message", append(clientFrame(opText, false, false, []byte("a"), key), clientFrame(opText, true, false, []byte("b"), key)...), errProtocol},
		{"bad deflate", clientFrame(opText, true, true, []byte{0xff, 0xff, 0xff}, key), errProtocol},
	} {
		var r frameReader
		if err := r.feed(tc.frame, 100, &recorder{}); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
	}
}

// A frame claiming a huge length is refused at its header, before any of
// it is held.
func TestFrameReaderRefusesHugeHeaderAtOnce(t *testing.T) {
	head := []byte{0x80 | opText, 0x80 | 127, 0x7f, 0, 0, 0, 0, 0, 0, 0}
	var r frameReader
	if err := r.feed(head, 1<<14, &recorder{}); !errors.Is(err, errTooLong) {
		t.Fatalf("got %v", err)
	}
}

func FuzzFrameReader(f *testing.F) {
	f.Add(clientFrame(opText, true, false, []byte("hello"), key), uint8(3))
	f.Add(clientFrame(opText, true, true, []byte{0xf2, 0x48, 0xcd, 0xc9, 0xc9, 0x07, 0}, key), uint8(1))
	f.Fuzz(func(t *testing.T, data []byte, split uint8) {
		var r frameReader
		at := min(int(split), len(data))
		if err := r.feed(append([]byte(nil), data[:at]...), 1<<14, &recorder{}); err != nil {
			return
		}
		_ = r.feed(append([]byte(nil), data[at:]...), 1<<14, &recorder{})
		if len(r.partial) > 1<<14+14 || len(r.msg) > 1<<14 {
			t.Fatalf("held %d + %d bytes", len(r.partial), len(r.msg))
		}
	})
}
