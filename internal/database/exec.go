package database

import (
	"context"
	"database/sql"
)

// Execer runs a statement: *sql.DB, *sql.Tx and *Stmts all do.
type Execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// Affected is how many rows an exec changed. It takes the exec's two
// results as they come, so a caller that only needs the count writes
// Affected(db.ExecContext(...)).
func Affected(res sql.Result, err error) (int64, error) {
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// Changed reports none when res changed no row: the row an UPDATE or
// DELETE names is gone, or did not match its condition. SQLite counts
// every row an UPDATE matched, even one set to the value it had.
func Changed(res sql.Result, none error) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return none
	}
	return nil
}

// ExecOne runs query, which must change a row, and reports none when it
// changed nothing.
func ExecOne(ctx context.Context, db Execer, none error, query string, args ...any) error {
	res, err := db.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	return Changed(res, none)
}
