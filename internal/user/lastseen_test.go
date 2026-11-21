package user

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"
)

type touchLog struct {
	mu      sync.Mutex
	batches [][]uint64
}

func (l *touchLog) TouchMany(_ context.Context, ids []uint64) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	b := slices.Clone(ids)
	slices.Sort(b)
	l.batches = append(l.batches, b)
	return nil
}

func TestLastSeenBatchesAndDedupes(t *testing.T) {
	log := &touchLog{}
	l := NewLastSeen(log)
	ctx := context.Background()
	for _, id := range []uint64{3, 1, 3, 2, 1} {
		_ = l.Touch(ctx, id)
	}
	if err := l.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	if err := l.Flush(ctx); err != nil { // nothing new: no statement
		t.Fatal(err)
	}
	_ = l.Touch(ctx, 9)
	if err := l.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	want := [][]uint64{{1, 2, 3}, {9}}
	if len(log.batches) != len(want) || !slices.Equal(log.batches[0], want[0]) || !slices.Equal(log.batches[1], want[1]) {
		t.Fatalf("batches = %v, want %v", log.batches, want)
	}
}

// Shutting down writes what was marked since the last tick.
func TestLastSeenFlushesOnStop(t *testing.T) {
	log := &touchLog{}
	l := NewLastSeen(log)
	ctx, stop := context.WithCancel(context.Background())
	go l.Run(ctx, time.Hour)
	_ = l.Touch(ctx, 7)
	stop()
	<-l.Done()
	if len(log.batches) != 1 || !slices.Equal(log.batches[0], []uint64{7}) {
		t.Fatalf("batches = %v", log.batches)
	}
}
