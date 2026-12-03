package message

import (
	"context"
	"testing"

	"github.com/v3danth/free-chat/internal/database/dbtest"
)

// BenchmarkInsertBatch is one group commit of a full batch (100 room
// lines) into SQLite with the app's settings (WAL, synchronous=NORMAL).
// Messages per second is 100 / (ns per op).
func BenchmarkInsertBatch(b *testing.B) {
	db := dbtest.Open(b)
	sender := dbtest.Guest(b, db, "ravi", 0)
	repo := NewRepository(db)
	batch := make([]Message, batchSize)
	next := uint64(1)
	for b.Loop() {
		for i := range batch {
			batch[i] = Message{ID: next, RoomID: 1, SenderID: sender, SenderName: "ravi", Body: "hello there, anyone around tonight?"}
			next++
		}
		if err := repo.InsertBatch(context.Background(), batch); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportMetric(float64(b.N*batchSize)/b.Elapsed().Seconds(), "msgs/s")
}
