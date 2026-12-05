// Package block stores who has blocked whom. A block works both ways: once
// either side blocks, neither can reach the other.
package block

import (
	"context"
	"database/sql"

	"github.com/v3danth/free-chat/internal/database"
)

type SQLiteRepository struct {
	db *sql.DB
	// stmts runs the fixed queries prepared; built-up SQL uses db.
	stmts *database.Stmts
}

func NewRepository(db *sql.DB) *SQLiteRepository {
	return &SQLiteRepository{db: db, stmts: database.NewStmts(db)}
}

// Between returns everyone user has blocked or been blocked by.
func (r *SQLiteRepository) Between(ctx context.Context, user uint64) (map[uint64]struct{}, error) {
	ids, err := database.Collect[uint64](ctx, r.stmts, `
		SELECT blocked_id FROM blocks WHERE blocker_id = ?
		UNION
		SELECT blocker_id FROM blocks WHERE blocked_id = ?`, user, user)
	if err != nil {
		return nil, err
	}
	set := make(map[uint64]struct{}, len(ids))
	for _, id := range ids {
		set[id] = struct{}{}
	}
	return set, nil
}

// Add blocks blocked for blocker and reports whether the block is new: a
// repeat is no news, and must not count against blocked twice.
func (r *SQLiteRepository) Add(ctx context.Context, blocker, blocked uint64) (bool, error) {
	n, err := database.Affected(r.stmts.ExecContext(ctx, `INSERT OR IGNORE INTO blocks (blocker_id, blocked_id) VALUES (?, ?)`, blocker, blocked))
	return n == 1, err
}

func (r *SQLiteRepository) Remove(ctx context.Context, blocker, blocked uint64) error {
	_, err := r.stmts.ExecContext(ctx, `DELETE FROM blocks WHERE blocker_id = ? AND blocked_id = ?`, blocker, blocked)
	return err
}
