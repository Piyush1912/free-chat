package karma

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/v3danth/free-chat/internal/database"
)

// Reason is one line of why a score is what it is.
type Reason struct {
	Event  Event  `json:"event"`
	Why    string `json:"why"`
	Count  int    `json:"count"`  // times it counted, after the daily caps
	Points int    `json:"points"` // what it added up to
}

// Score is a person's karma and how it came about, for the desk.
type Score struct {
	UserID  uint64   `json:"user_id"`
	Points  int      `json:"points"`
	Band    Band     `json:"band"`
	Reasons []Reason `json:"reasons"` // largest effect first
}

// Store keeps events in SQLite. Only the event and its time are stored:
// points come from Rules when a score is read.
type Store struct{ db *sql.DB }

func NewStore(db *sql.DB) *Store { return &Store{db: db} }

type record struct {
	user  uint64
	event Event
	at    time.Time
	actor uint64 // who caused it, for Distinct rules; 0 when it does not matter
}

// insert writes records in one statement.
func (s *Store) insert(ctx context.Context, rs []record) error {
	var b strings.Builder
	b.WriteString(`INSERT INTO karma_events (user_id, event, at, actor_id) VALUES `)
	args := make([]any, 0, 4*len(rs))
	for i, r := range rs {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString("(?, ?, ?, NULLIF(?, 0))")
		args = append(args, r.user, string(r.event), database.Time(r.at), r.actor)
	}
	_, err := s.db.ExecContext(ctx, b.String(), args...)
	return err
}

// Scores reads the score of each user in users over Window.
func (s *Store) Scores(ctx context.Context, users []uint64) (map[uint64]Score, error) {
	out := make(map[uint64]Score, len(users))
	if len(users) == 0 {
		return out, nil
	}
	in, args := database.In(users)
	args = append([]any{database.Time(time.Now().Add(-Window))}, args...)
	tally := map[uint64]map[Event]int{} // counted events, after the caps
	// Events anyone could cause: one row per user, event and day, each day
	// capped. Events with an actor: the distinct people in the window.
	err := s.tallyRows(ctx, tally, `
		SELECT user_id, event, COUNT(*) FROM karma_events
		WHERE at > ? AND user_id IN `+in+` AND actor_id IS NULL
		GROUP BY user_id, event, substr(at, 1, 10)`, args)
	if err == nil {
		err = s.tallyRows(ctx, tally, `
			SELECT user_id, event, COUNT(DISTINCT actor_id) FROM karma_events
			WHERE at > ? AND user_id IN `+in+` AND actor_id IS NOT NULL
			GROUP BY user_id, event`, args)
	}
	if err != nil {
		return nil, fmt.Errorf("karma scores: %w", err)
	}
	for _, u := range users {
		out[u] = scoreOf(u, tally[u])
	}
	return out, nil
}

// tallyRows adds (user, event, count) rows from query to tally, each count
// capped by its rule's DailyCap.
func (s *Store) tallyRows(ctx context.Context, tally map[uint64]map[Event]int, query string, args []any) error {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			user  uint64
			event string
			n     int
		)
		if err := rows.Scan(&user, &event, &n); err != nil {
			return err
		}
		if cap := Rules[Event(event)].DailyCap; cap > 0 {
			n = min(n, cap)
		}
		if tally[user] == nil {
			tally[user] = map[Event]int{}
		}
		tally[user][Event(event)] += n
	}
	return rows.Err()
}

// scoreOf adds up counted events with Rules.
func scoreOf(user uint64, counts map[Event]int) Score {
	sc := Score{UserID: user, Reasons: []Reason{}}
	for e, n := range counts {
		rule, known := Rules[e]
		if !known {
			continue // an event the rules no longer have
		}
		p := rule.Points * n
		sc.Points += p
		sc.Reasons = append(sc.Reasons, Reason{Event: e, Why: rule.Why, Count: n, Points: p})
	}
	slices.SortFunc(sc.Reasons, func(a, b Reason) int { return abs(b.Points) - abs(a.Points) })
	sc.Band = BandOf(sc.Points)
	return sc
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// Purge forgets events older than Window, which no score counts.
func (s *Store) Purge(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM karma_events WHERE at <= ?`, database.Time(time.Now().Add(-Window)))
	return err
}

// Recorder takes events from anywhere without waiting on the database:
// they are queued and written in batches, as chat messages are
// (message.Writer). A full queue drops events (counted, logged): karma is
// a signal, and must never slow chat down.
type Recorder struct {
	store   *Store
	in      chan record
	dropped atomic.Int64
}

// recorderQueue holds a few seconds of events at a busy moment.
const recorderQueue = 8192

func NewRecorder(store *Store) *Recorder {
	return &Recorder{store: store, in: make(chan record, recorderQueue)}
}

// Add records that user did e now. It never blocks. A nil Recorder records
// nothing, so callers need no check.
func (r *Recorder) Add(user uint64, e Event) { r.AddBy(user, e, 0) }

// AddBy records that actor caused e for user now, for Distinct rules,
// which count each actor once.
func (r *Recorder) AddBy(user uint64, e Event, actor uint64) {
	if r == nil || user == 0 {
		return
	}
	select {
	case r.in <- record{user: user, event: e, at: time.Now(), actor: actor}:
	default:
		r.dropped.Add(1)
	}
}

// Run writes queued events every second until ctx ends, then the rest.
func (r *Recorder) Run(ctx context.Context) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	batch := make([]record, 0, 500)
	flush := func() {
		if len(batch) == 0 {
			return
		}
		wctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := r.store.insert(wctx, batch); err != nil {
			slog.Warn("karma write", "events", len(batch), "err", err)
		}
		batch = batch[:0]
	}
	for {
		select {
		case rec := <-r.in:
			if batch = append(batch, rec); len(batch) == cap(batch) {
				flush()
			}
		case <-tick.C:
			if n := r.dropped.Swap(0); n > 0 {
				slog.Warn("karma events dropped", "events", n)
			}
			flush()
		case <-ctx.Done():
			for {
				select {
				case rec := <-r.in:
					// In batches like the loop above: one insert of a full
					// queue would pass SQLite's limit on parameters (32,766)
					// and lose every event in it.
					if batch = append(batch, rec); len(batch) == cap(batch) {
						flush()
					}
				default:
					flush()
					return
				}
			}
		}
	}
}
