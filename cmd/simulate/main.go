// Command simulate fills a local Drift server with scripted guests, so a
// person testing in a browser meets every chat state from both sides:
// knocks in and out, replies, declines, the reveal ladder, reloads and
// people leaving and coming back. Bots also send images of many types and
// sizes (images.go), now and then a file the server must refuse, and
// members (-members) set a profile photo that shows after "get closer".
// Every refusal the server sends a bot is logged; an unexpected one is a
// bug worth reading.
//
//	go run ./cmd/simulate -bots 6 -members 2 -target "Your Name"
package main

import (
	"context"
	"crypto/rand"
	"flag"
	"log/slog"
	mathrand "math/rand/v2"
	"os"
	"os/signal"
	"strings"
	"sync"
	"time"
)

func main() {
	server := flag.String("url", "http://localhost:8080", "server to fill")
	bots := flag.Int("bots", 6, "how many guests to run (the server allows 30 sign-ups per 10 minutes per IP)")
	members := flag.Int("members", 0, "how many of the bots join as members with a profile photo")
	target := flag.String("target", "", "name of the person testing; bots knock on them")
	runFor := flag.Duration("for", 15*time.Minute, "how long to run")
	pace := flag.Duration("pace", 6*time.Second, "average gap between a bot's own moves")
	names := flag.String("names", "", "comma-separated personas to run first (members are the first ones); a member's name stays taken after its run")
	flag.Parse()

	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))
	if *bots < 1 || *bots > len(personas) || *members < 0 || *members > *bots {
		slog.Error("bots or members out of range", "bots", *bots, "max", len(personas), "members", *members)
		os.Exit(2)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, *runFor)
	defer cancel()

	good, bad := split(newCorpus())
	cfg := config{server: *server, target: *target, pace: *pace, good: good, bad: bad, runTag: strings.ToLower(rand.Text()[:6])}
	tally := newTally()
	var named []string
	if *names != "" {
		named = strings.Split(*names, ",")
	}
	picks, err := castOf(named, *bots, mathrand.Perm(len(personas)))
	if err != nil {
		slog.Error("bad -names", "err", err)
		os.Exit(2)
	}
	slog.Info("simulation started", "bots", *bots, "members", *members, "run", cfg.runTag, "target", *target, "for", *runFor)

	var wg sync.WaitGroup
	for i, p := range picks {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// Staggered arrivals look like a room filling up, and keep the
			// sign-up limiter from seeing a burst.
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Duration(i) * 1500 * time.Millisecond):
			}
			photo := -1 // a guest
			if i < *members {
				photo = i
			}
			b, err := newBot(ctx, cfg, personas[p], tally, uint64(i), photo)
			if err != nil {
				slog.Error("bot could not start", "bot", personas[p].Name, "err", err)
				return
			}
			b.run(ctx)
		}()
	}
	wg.Wait()
	tally.log()
}
