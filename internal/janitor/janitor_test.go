package janitor

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/id"
)

type fakeStore struct {
	remaining int64
	cutoffs   []uint64
	online    []uint64
	keys      []string
	guests    []uint64
	originals []string
}

func (f *fakeStore) PurgeMessages(_ context.Context, cutoff uint64, batch int) (int64, error) {
	f.cutoffs = append(f.cutoffs, cutoff)
	n := min(f.remaining, int64(batch))
	f.remaining -= n
	return n, nil
}

func (f *fakeStore) ExpireGuests(_ context.Context, _ time.Time, online []uint64) ([]uint64, []string, error) {
	f.online = online
	return f.guests, f.keys, nil
}

func (f *fakeStore) PurgeExpiredIPBans(context.Context) (int64, error)   { return 0, nil }
func (f *fakeStore) PurgeDevices(context.Context, time.Time) error       { return nil }
func (f *fakeStore) PurgeKarma(context.Context) error                    { return nil }
func (f *fakeStore) PurgeLetters(context.Context, uint64) (int64, error) { return 0, nil }
func (f *fakeStore) PurgeViews(context.Context, uint64) (int64, error)   { return 0, nil }
func (f *fakeStore) PurgeOriginals(context.Context, time.Time) ([]string, error) {
	return f.originals, nil
}

type fakeFiles struct{ deleted []string }

func (f *fakeFiles) DeleteFiles(key string) { f.deleted = append(f.deleted, key) }

type fakeLive struct {
	online        []uint64
	forgotBefore  uint64
	forgotSenders []uint64
}

func (f *fakeLive) OnlineIDs() []uint64 { return f.online }
func (f *fakeLive) Forget(before uint64, senders []uint64) {
	f.forgotBefore, f.forgotSenders = before, senders
}

func TestSweep(t *testing.T) {
	store := &fakeStore{remaining: 12_000, keys: []string{"a", "b"}, guests: []uint64{40, 41}, originals: []string{"o", "blurred"}}
	files := &fakeFiles{}
	live := &fakeLive{online: []uint64{7}}
	now := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)

	Sweep(context.Background(), store, files, live, 7*24*time.Hour, now)

	if len(store.cutoffs) != 3 || store.remaining != 0 {
		t.Fatalf("expected 3 batches to purge 12000 rows, got %d (left %d)", len(store.cutoffs), store.remaining)
	}
	if want := id.Floor(now.Add(-7 * 24 * time.Hour)); store.cutoffs[0] != want {
		t.Fatalf("cutoff id = %d, want %d", store.cutoffs[0], want)
	}
	if !slices.Equal(store.online, []uint64{7}) {
		t.Fatal("online users must be excluded from expiry")
	}
	if !slices.Equal(files.deleted, []string{"a", "b", "o", "blurred"}) {
		t.Fatalf("deleted files = %v", files.deleted)
	}
	if live.forgotBefore != store.cutoffs[0] || !slices.Equal(live.forgotSenders, []uint64{40, 41}) {
		t.Fatalf("the hub must forget what was deleted: before=%d senders=%v", live.forgotBefore, live.forgotSenders)
	}
}

type fakeUserStore struct {
	deleted uint64
	keys    []string
}

func (f *fakeUserStore) DeleteUser(_ context.Context, id uint64) ([]string, error) {
	f.deleted = id
	return f.keys, nil
}

// Removing an account deletes its row, its files and its room lines.
func TestAccountsRemove(t *testing.T) {
	store, files, live := &fakeUserStore{keys: []string{"a", "b"}}, &fakeFiles{}, &fakeLive{}
	if err := (Accounts{Store: store, Files: files, Live: live}).Remove(context.Background(), 9); err != nil {
		t.Fatal(err)
	}
	if store.deleted != 9 || len(files.deleted) != 2 || len(live.forgotSenders) != 1 || live.forgotSenders[0] != 9 {
		t.Fatalf("deleted %d, files %v, forgot %v", store.deleted, files.deleted, live.forgotSenders)
	}
}
