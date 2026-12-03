// Command spambot attacks a Drift server the way a spammer would and
// reports, tactic by tactic, what reached other people. It signs up like
// the web app (proof of work included), so it tests the real defences: the
// repeat check, rate limits, mutes, the word and contact filter, the knock
// limit and the sign-up limit.
//
// Run it only against your own server, started with BEHIND_PROXY=true so
// each spammer can come from its own made-up address:
//
//	BEHIND_PROXY=true go run ./cmd/server
//	go run ./cmd/spambot -url http://localhost:8080
package main

import (
	"context"
	"flag"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"sync/atomic"
	"time"
)

func main() {
	server := flag.String("url", "http://localhost:8080", "Drift server to attack (your own)")
	targets := flag.Int("targets", 10, "people to knock on")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	w, err := newWorld(ctx, *server, *targets)
	if err != nil {
		fmt.Fprintln(os.Stderr, "spambot:", err)
		os.Exit(1)
	}
	through := 0
	for _, t := range tactics {
		o, err := t.run(ctx, w)
		if err != nil {
			fmt.Printf("%-32s  error: %v\n", t.name, err)
			through++
			continue
		}
		o.name = t.name
		printOutcome(o)
		if o.verdict == "GOT THROUGH" {
			through++
		}
	}
	if through > 0 {
		os.Exit(1)
	}
}

// newWorld signs up the listener and the knock targets, each from its own
// address.
func newWorld(ctx context.Context, server string, targets int) (*world, error) {
	var next atomic.Uint32
	base := rand.IntN(200)
	w := &world{server: server, nextIP: func() string {
		n := next.Add(1)
		return "10." + strconv.Itoa(100+base/4) + "." + strconv.Itoa(int(n)) + ".7"
	}}
	var err error
	if w.listener, err = signUp(ctx, server, w.nextIP(), uniqueName("listener")); err != nil {
		return nil, err
	}
	for range targets {
		t, err := signUp(ctx, server, w.nextIP(), uniqueName("target"))
		if err != nil {
			return nil, err
		}
		w.targets = append(w.targets, t)
	}
	time.Sleep(time.Second) // everyone's join goes out
	return w, nil
}

func printOutcome(o outcome) {
	fmt.Printf("%-32s  %-11s  sent %2d  reached %2d  replies %v\n", o.name, o.verdict, o.sent, o.reached, sortedReplies(o.replies))
	for _, d := range o.detail {
		fmt.Println("    " + d)
	}
}

func sortedReplies(m map[string]int) []string {
	out := make([]string, 0, len(m))
	for _, k := range slices.Sorted(maps.Keys(m)) {
		out = append(out, k+"="+strconv.Itoa(m[k]))
	}
	return out
}

// uniqueName is a guest name that is free: names are unique among the
// people online, and the filter rewrites long digit runs, so the suffix is
// short.
func uniqueName(prefix string) string {
	return prefix + strconv.Itoa(1000+rand.IntN(9000))
}
