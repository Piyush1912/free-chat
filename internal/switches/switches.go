// Package switches lets staff turn a way in off during an attack, in
// seconds and without a deploy: new accounts, guest cards, photo uploads.
// The state lives in memory, because every sign-up and upload reads it,
// and in the switches table, so a restart keeps it.
package switches

import (
	"context"
	"database/sql"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/v3danth/free-chat/internal/apperr"
	"github.com/v3danth/free-chat/internal/database"
)

// Name is one switch.
type Name string

const (
	Signups Name = "signups" // new accounts, and guests saving their card
	Guests  Name = "guests"  // new guest cards
	Photos  Name = "photos"  // photo and voice uploads
)

// All is every switch, in the order the control panel shows them.
var All = []Name{Signups, Guests, Photos}

// paused is the answer to someone using a switched-off way in. It does
// not say why: a spammer learns nothing they could work around.
var paused = map[Name]*apperr.Error{
	Signups: apperr.New(apperr.Paused, "new accounts are paused for a short while, please try again later"),
	Guests:  apperr.New(apperr.Paused, "guest cards are paused for a short while; sign in, or try again later"),
	Photos:  apperr.New(apperr.Paused, "photos are paused for a short while, please try again later"),
}

var ErrUnknown = apperr.New(apperr.Invalid, "unknown switch")

// State is one switch as the control panel shows it.
type State struct {
	Name      Name       `json:"name"`
	Off       bool       `json:"off"`
	ChangedBy string     `json:"changed_by,omitempty"`
	ChangedAt *time.Time `json:"changed_at,omitempty"`
}

// Board holds every switch.
type Board struct {
	db  *sql.DB
	off map[Name]*atomic.Bool
	now func() time.Time
}

// Load reads the saved switches. A missing row is on.
func Load(ctx context.Context, db *sql.DB) (*Board, error) {
	b := &Board{db: db, off: make(map[Name]*atomic.Bool, len(All)), now: time.Now}
	for _, n := range All {
		b.off[n] = new(atomic.Bool)
	}
	rows, err := db.QueryContext(ctx, `SELECT name, off FROM switches`)
	if err != nil {
		return nil, fmt.Errorf("load switches: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			n   Name
			off bool
		)
		if err := rows.Scan(&n, &off); err != nil {
			return nil, fmt.Errorf("read switch: %w", err)
		}
		if flag, ok := b.off[n]; ok {
			flag.Store(off)
		}
	}
	return b, rows.Err()
}

// Check is nil while n is on, and the paused error while it is off. A nil
// board (tests, tools) has every switch on.
func (b *Board) Check(n Name) error {
	if b != nil && b.off[n].Load() {
		return paused[n]
	}
	return nil
}

// Set saves n as off or on. The caller writes the audit log.
func (b *Board) Set(ctx context.Context, n Name, off bool, actorID uint64) error {
	flag, ok := b.off[n]
	if !ok {
		return ErrUnknown
	}
	_, err := b.db.ExecContext(ctx, `INSERT INTO switches (name, off, changed_by, changed_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (name) DO UPDATE SET off = excluded.off, changed_by = excluded.changed_by, changed_at = excluded.changed_at`,
		n, off, actor(actorID), database.Time(b.now()))
	if err != nil {
		return fmt.Errorf("save switch %s: %w", n, err)
	}
	flag.Store(off)
	return nil
}

// actor is NULL for 0, the system rather than a staff member.
func actor(id uint64) any {
	if id == 0 {
		return nil
	}
	return id
}

// States lists every switch with who changed it last.
func (b *Board) States(ctx context.Context) ([]State, error) {
	saved := make(map[Name]State, len(All))
	rows, err := b.db.QueryContext(ctx, `SELECT s.name, s.changed_at, COALESCE(u.name, '')
		FROM switches s LEFT JOIN users u ON u.id = s.changed_by`)
	if err != nil {
		return nil, fmt.Errorf("list switches: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			st State
			at sql.NullTime
		)
		if err := rows.Scan(&st.Name, &at, &st.ChangedBy); err != nil {
			return nil, fmt.Errorf("read switch: %w", err)
		}
		st.ChangedAt = database.TimePtr(at)
		saved[st.Name] = st
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	list := make([]State, len(All))
	for i, n := range All {
		list[i] = saved[n]
		list[i].Name = n
		list[i].Off = b.off[n].Load()
	}
	return list, nil
}

// Parse checks a switch name from a request.
func Parse(s string) (Name, error) {
	for _, n := range All {
		if string(n) == s {
			return n, nil
		}
	}
	return "", ErrUnknown
}
