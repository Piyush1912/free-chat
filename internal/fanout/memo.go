package fanout

import "unsafe"

// Most listeners in a pass get the same batch: the room's new lines and
// presence changes, each built once by the caller and handed to everyone
// as the same []byte. With permessage-deflate and no context takeover, the
// same bytes always compress to the same frame, so the sender compresses
// a batch once per pass and copies the frame to every other listener
// holding it. At 12,000 people deflating each listener's copy was 35% of
// the server's CPU (docs/perf); BenchmarkEncodeSharedBatch measures it.
//
// A batch is known by the identity of its messages (the address and
// length of each slice), not their bytes, so the lookup costs a few
// words per message. A hit is checked against the full list, never the
// hash alone: a false hit would send one person's batch to another.
// Slices handed to Send are never modified, so the same address and
// length within a pass is the same message.

// memoEntry is one batch frame made this pass.
type memoEntry struct {
	keyStart, keyEnd     int // its messages' identities, in batchMemo.keys
	frameStart, frameEnd int // the frame, in Sender.arena
}

// batchMemo is owned by the sender goroutine and emptied each pass.
type batchMemo struct {
	byHash map[uint64]memoEntry
	keys   []uintptr // address, length, address, length...
}

// startPass empties the memo: arena offsets are only good for one pass.
func (s *Sender) startPass() {
	if s.memo.byHash == nil {
		s.memo.byHash = make(map[uint64]memoEntry)
	}
	clear(s.memo.byHash)
	s.memo.keys = s.memo.keys[:0]
}

// batchHash mixes each message's address and length (FNV-1a over words).
func batchHash(items []item) uint64 {
	h := uint64(14695981039346656037)
	for _, it := range items {
		h = (h ^ uint64(uintptr(unsafe.Pointer(unsafe.SliceData(it.msg))))) * 1099511628211
		h = (h ^ uint64(len(it.msg))) * 1099511628211
	}
	return h
}

// sameBatch reports whether items are exactly the messages stored for e.
func (s *Sender) sameBatch(e memoEntry, items []item) bool {
	key := s.memo.keys[e.keyStart:e.keyEnd]
	if len(key) != 2*len(items) {
		return false
	}
	for i, it := range items {
		if key[2*i] != uintptr(unsafe.Pointer(unsafe.SliceData(it.msg))) || key[2*i+1] != uintptr(len(it.msg)) {
			return false
		}
	}
	return true
}

// appendBatch appends the deflated text frame of items, joined, to the
// arena: copied from earlier in the pass when a listener already got the
// same batch, otherwise joined, compressed and remembered.
func (s *Sender) appendBatch(items []item, size int) {
	h := batchHash(items)
	e, seen := s.memo.byHash[h]
	if seen && s.sameBatch(e, items) {
		s.arena = append(s.arena, s.arena[e.frameStart:e.frameEnd]...)
		return
	}
	start := len(s.arena)
	s.arena = s.fw.appendFrame(s.arena, opText, s.joined(items, size), true, s.opts.CompressFrom)
	if seen {
		return // a different batch with the same hash: keep the first
	}
	keyStart := len(s.memo.keys)
	for _, it := range items {
		s.memo.keys = append(s.memo.keys, uintptr(unsafe.Pointer(unsafe.SliceData(it.msg))), uintptr(len(it.msg)))
	}
	s.memo.byHash[h] = memoEntry{keyStart: keyStart, keyEnd: len(s.memo.keys), frameStart: start, frameEnd: len(s.arena)}
}
