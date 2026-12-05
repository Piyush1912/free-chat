package main

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// A soak trial holds n people in the room for a while and counts every
// request that failed. A request is a connection attempt or a room line;
// it fails when the connection is refused, the server drops the
// connection, or the line never comes back to its sender or comes back
// later than slowTrip (too late to be a conversation).
const slowTrip = 5 * time.Second

// soakConfig is one capacity search.
type soakConfig struct {
	from, to, step int           // first trial, largest trial, precision of the answer
	rate           float64       // people joining per second during the ramp
	hold           time.Duration // how long everyone stays once all have joined
	talkers        int           // how many of them talk (one line per chatGap)
	maxFail        float64       // the share of failed requests a trial may have
	settle         time.Duration // pause between trials so the server sheds the last crowd
}

// trial is what one soak run saw.
type trial struct {
	people                  int
	connects, connectFailed int
	dropped                 int
	sent, lost, slow        int
	trips                   []time.Duration
	ramp, elapsed           time.Duration
	framesPerSecond         int
}

func (t trial) requests() int { return t.connects + t.connectFailed + t.sent }
func (t trial) failures() int { return t.connectFailed + t.dropped + t.lost + t.slow }

func (t trial) failRate() float64 {
	if t.requests() == 0 {
		return 1
	}
	return float64(t.failures()) / float64(t.requests())
}

// nextTrial is the capacity search: double while trials pass, then bisect
// between the largest pass and the smallest failure until they are step
// apart. It returns 0 when the search is done.
func nextTrial(cfg soakConfig, pass, fail int) int {
	if fail == 0 {
		if pass == 0 {
			return cfg.from
		}
		if pass >= cfg.to {
			return 0
		}
		return min(pass*2, cfg.to)
	}
	if fail-pass <= cfg.step {
		return 0
	}
	mid := (pass + fail) / 2
	return mid - mid%cfg.step
}

// findCapacity runs trials until the search ends and prints the answer:
// the largest crowd held for cfg.hold with under cfg.maxFail failing.
func findCapacity(ctx context.Context, server, signupServer string, cfg soakConfig) {
	var people []string
	pass, fail := 0, 0
	for n := nextTrial(cfg, 0, 0); n > 0; n = nextTrial(cfg, pass, fail) {
		if len(people) < n {
			more, err := signUpCrowd(ctx, signupServer, n-len(people))
			if err != nil {
				slog.Error("could not sign up the crowd", "err", err)
				return
			}
			people = append(people, more...)
		}
		t := soakTrial(ctx, server, people[:n], cfg)
		ok := t.failRate() < cfg.maxFail
		fmt.Println(trialLine(t, ok))
		if ok {
			pass = n
		} else {
			fail = n
		}
		time.Sleep(cfg.settle)
	}
	fmt.Printf("\nCapacity: %d people held for %s with under %.1f%% of requests failing", pass, cfg.hold, cfg.maxFail*100)
	if fail > 0 {
		fmt.Printf(" (%d failed)", fail)
	}
	fmt.Println()
}

func trialLine(t trial, ok bool) string {
	verdict := "FAIL"
	if ok {
		verdict = "pass"
	}
	s := summarize("", t.trips, 0, 0)
	return fmt.Sprintf("%s %6d people  ramp %-6s  connects %d (+%d failed, %d busy waits)  dropped %d  lines %d lost %d slow %d  failed %.2f%%  trip p50 %s p99 %s  frames/s %d",
		verdict, t.people, t.ramp.Round(time.Second), t.connects, t.connectFailed, busyWaits.Swap(0), t.dropped, t.sent, t.lost, t.slow,
		t.failRate()*100, ms(s.P50), ms(s.P99), t.framesPerSecond)
}

// soakTrial ramps tokens into the room at cfg.rate, then keeps them there
// for cfg.hold. Talkers start talking as soon as they are in, so joins
// happen while the room is busy, as they do for real.
func soakTrial(ctx context.Context, server string, tokens []string, cfg soakConfig) trial {
	t := trial{people: len(tokens)}
	var (
		failed    atomic.Int64
		delivered atomic.Int64
		wg        sync.WaitGroup
	)
	members := make([]*member, len(tokens))
	gap := time.Duration(float64(time.Second) / cfg.rate)
	start := time.Now()
	rampEnd := start.Add(time.Duration(len(tokens)) * gap)
	deadline := rampEnd.Add(cfg.hold)
	tick := time.NewTicker(gap)
	for i, tok := range tokens {
		<-tick.C
		wg.Go(func() {
			conn, _, err := connect(ctx, server, tok)
			if err != nil {
				if failed.Add(1) == 1 {
					slog.Warn("first failed connect", "people", len(tokens), "err", err)
				}
				return
			}
			m := listen(conn, "s"+strconv.Itoa(len(tokens))+"x"+strconv.Itoa(i)+" ", &delivered)
			members[i] = m // each goroutine owns one slot; wg.Wait publishes them
			if i < cfg.talkers {
				m.speak(i, cfg.talkers, deadline)
			}
		})
	}
	tick.Stop()
	t.ramp = time.Since(start)
	wg.Wait() // talkers return at the deadline
	time.Sleep(time.Until(deadline) + 3*time.Second)
	t.elapsed = time.Since(start)

	for _, m := range members {
		if m == nil {
			continue
		}
		t.connects++
		res := m.stop()
		if res.dropped {
			t.dropped++
		}
		t.sent += res.sent
		t.lost += res.lost
		for _, d := range res.trips {
			if d > slowTrip {
				t.slow++
			}
		}
		t.trips = append(t.trips, res.trips...)
	}
	t.connectFailed = int(failed.Load())
	t.framesPerSecond = int(float64(delivered.Load()) / t.elapsed.Seconds())
	return t
}
