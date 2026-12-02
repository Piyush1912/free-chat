package rooms

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/v3danth/free-chat/internal/database"
)

// MySQLStore keeps the rooms. A closed room keeps its row (and its old
// messages) with is_live off, so opening a room of the same name again
// brings it back instead of failing on the slug.
type MySQLStore struct {
	db *sql.DB
}

func NewStore(db *sql.DB) *MySQLStore {
	return &MySQLStore{db: db}
}

// Live lists the open rooms, oldest first, which is the order people see.
func (s *MySQLStore) Live(ctx context.Context) ([]Room, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, slug, name FROM rooms WHERE is_live ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list rooms: %w", err)
	}
	defer rows.Close()
	var out []Room
	for rows.Next() {
		var r Room
		if err := rows.Scan(&r.ID, &r.Slug, &r.Name); err != nil {
			return nil, fmt.Errorf("scan room: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Open makes a room with a name ParseName accepted, or reopens a closed
// room with the same slug. It runs in one transaction so two admins
// cannot both pass the cap or the name check. by 0 means no person (a
// script or a test).
func (s *MySQLStore) Open(ctx context.Context, name string, by uint64) (Room, error) {
	r := Room{Slug: slugOf(name), Name: name}
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var live int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM rooms WHERE is_live FOR UPDATE`).Scan(&live); err != nil {
			return fmt.Errorf("count rooms: %w", err)
		}
		var isLive bool
		err := tx.QueryRowContext(ctx, `SELECT id, is_live FROM rooms WHERE slug = ? FOR UPDATE`, r.Slug).Scan(&r.ID, &isLive)
		switch {
		case err == nil && isLive:
			return ErrExists
		case live >= MaxLive:
			return ErrTooMany
		case err == nil:
			_, err = tx.ExecContext(ctx, `UPDATE rooms SET name = ?, is_live = TRUE WHERE id = ?`, name, r.ID)
			return wrap("reopen room", err)
		case !errors.Is(err, sql.ErrNoRows):
			return fmt.Errorf("find room: %w", err)
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO rooms (slug, name, is_live, created_by) VALUES (?, ?, TRUE, NULLIF(?, 0))`, r.Slug, name, by)
		if err != nil {
			return fmt.Errorf("insert room: %w", err)
		}
		id, err := res.LastInsertId()
		r.ID = uint64(id)
		return wrap("room id", err)
	})
	return r, err
}

// Rename changes an open room's name, and its slug with it.
func (s *MySQLStore) Rename(ctx context.Context, id uint64, name string) (Room, error) {
	r := Room{ID: id, Slug: slugOf(name), Name: name}
	res, err := s.db.ExecContext(ctx, `UPDATE rooms SET slug = ?, name = ? WHERE id = ? AND is_live`, r.Slug, name, id)
	if database.IsDuplicateKey(err) {
		return r, ErrExists
	}
	if err != nil {
		return r, fmt.Errorf("rename room %d: %w", id, err)
	}
	return r, mustChange(res)
}

// Close takes an open room off the list. The main room stays.
func (s *MySQLStore) Close(ctx context.Context, id uint64) error {
	if id == Main {
		return ErrMain
	}
	res, err := s.db.ExecContext(ctx, `UPDATE rooms SET is_live = FALSE WHERE id = ? AND is_live`, id)
	if err != nil {
		return fmt.Errorf("close room %d: %w", id, err)
	}
	return mustChange(res)
}

func (s *MySQLStore) inTx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return wrap("commit", tx.Commit())
}

// mustChange reports ErrNotFound when an update matched no open room.
// The pool counts rows matched, not changed (ClientFoundRows), so a rename
// to the same name still counts.
func mustChange(res sql.Result) error {
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func wrap(what string, err error) error {
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}
