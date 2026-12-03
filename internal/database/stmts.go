package database

import (
	"context"
	"database/sql"
	"sync"
)

// Stmts prepares each SQL text once and reuses it. The SQLite driver has
// no statement cache, so a plain db.QueryRowContext parses and plans its
// SQL every time: 6.1 µs for a user lookup against 2.9 µs prepared
// (BenchmarkQueryReparsed, BenchmarkQueryPrepared). database/sql's Stmt
// re-prepares itself on each pooled connection the first time it runs
// there, so one Stmt serves the whole pool.
//
// Use it only for SQL whose text is fixed in the code. Text built at run
// time (an IN list, a multi-row INSERT) would add a statement per shape;
// past maxStmts such text simply runs unprepared, so the cache stays
// bounded either way.
type Stmts struct {
	db *sql.DB

	mu    sync.RWMutex
	stmts map[string]*sql.Stmt
}

// maxStmts bounds the cache; the app has a few dozen fixed queries.
const maxStmts = 256

func NewStmts(db *sql.DB) *Stmts {
	return &Stmts{db: db, stmts: make(map[string]*sql.Stmt)}
}

// prepared is query's statement, prepared on first use, or nil when it
// cannot be (the cache is full, or preparing failed: the plain call that
// follows reports the error).
func (s *Stmts) prepared(ctx context.Context, query string) *sql.Stmt {
	s.mu.RLock()
	stmt, ok := s.stmts[query]
	full := len(s.stmts) >= maxStmts
	s.mu.RUnlock()
	if ok || full {
		return stmt
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if stmt, ok := s.stmts[query]; ok {
		return stmt // another caller prepared it meanwhile
	}
	stmt, err := s.db.PrepareContext(ctx, query)
	if err != nil {
		return nil
	}
	s.stmts[query] = stmt
	return stmt
}

func (s *Stmts) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	if stmt := s.prepared(ctx, query); stmt != nil {
		return stmt.QueryRowContext(ctx, args...)
	}
	return s.db.QueryRowContext(ctx, query, args...)
}

func (s *Stmts) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	if stmt := s.prepared(ctx, query); stmt != nil {
		return stmt.QueryContext(ctx, args...)
	}
	return s.db.QueryContext(ctx, query, args...)
}

func (s *Stmts) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	if stmt := s.prepared(ctx, query); stmt != nil {
		return stmt.ExecContext(ctx, args...)
	}
	return s.db.ExecContext(ctx, query, args...)
}
