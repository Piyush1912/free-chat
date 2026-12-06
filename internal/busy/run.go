package busy

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

// Store is what the sampler needs from storage (SQLiteStore).
type Store interface {
	Record(ctx context.Context, slot int64, counts map[string]int) error
	Load(ctx context.Context) (map[string]Day, error)
}

// Live is the chat hub: it counts the people in each place room and
// shows each place's window in hello.
type Live interface {
	PlaceCounts() map[string]int
	SetBusy(windows map[string]Window)
}

// dbTimeout bounds each sample's database work.
const dbTimeout = 10 * time.Second

// Slot is t's whole hours since the Unix epoch; Slot(t)%24 is t's UTC hour.
func Slot(t time.Time) int64 { return t.Unix() / 3600 }

// Run shows the stored windows at once, then checks every interval and
// takes one sample in each new hour, until ctx ends. Checking more often
// than hourly means each sample is taken early in its hour, whatever time
// the server started.
func Run(ctx context.Context, store Store, live Live, every time.Duration) {
	loadCtx, cancel := context.WithTimeout(ctx, dbTimeout)
	err := refresh(loadCtx, store, live)
	cancel()
	if err != nil && !errors.Is(err, context.Canceled) {
		slog.Error("load busy hours", "err", err)
	}
	t := time.NewTicker(every)
	defer t.Stop()
	last := int64(-1)
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			slot := Slot(now)
			if slot == last {
				continue
			}
			if err := Sample(ctx, store, live, slot); err != nil {
				if !errors.Is(err, context.Canceled) {
					slog.Error("sample busy hours", "err", err)
				}
				continue // try again at the next check
			}
			last = slot
		}
	}
}

// Sample records the people in each place now as slot's sample and shows
// the windows that result.
func Sample(ctx context.Context, store Store, live Live, slot int64) error {
	counts := live.PlaceCounts()
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	if err := store.Record(ctx, slot, counts); err != nil {
		return err
	}
	slog.Debug("busy hours sampled", "places", len(counts), "hour", slot%hoursPerDay)
	return refresh(ctx, store, live)
}

// refresh hands live the windows from every stored sample.
func refresh(ctx context.Context, store Store, live Live) error {
	days, err := store.Load(ctx)
	if err != nil {
		return err
	}
	live.SetBusy(Windows(days))
	return nil
}
