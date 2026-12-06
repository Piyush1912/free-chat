// Package database opens the app's SQLite database and holds the small
// helpers every repository shares.
package database

import (
	"context"
	"database/sql"
	_ "embed" // schema.sql
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/mattn/go-sqlite3"
)

//go:embed schema.sql
var schema string

// schemaVersion is stored in PRAGMA user_version once schema.sql is loaded.
const schemaVersion = 13

// upgrades bring a database from the version it is keyed by to the next,
// so a dev database keeps its accounts across a small schema change.
// schema.sql always holds the newest schema for a fresh database.
var upgrades = map[int]string{
	1: `ALTER TABLE media ADD COLUMN duration_ms INTEGER NOT NULL DEFAULT 0`,
	2: `CREATE TABLE devices (
		user_id   INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
		kind      TEXT NOT NULL CHECK (kind IN ('id', 'print')),
		hash      BLOB NOT NULL,
		last_seen DATETIME NOT NULL,
		PRIMARY KEY (user_id, kind, hash)
	);
	CREATE INDEX idx_devices_hash ON devices (kind, hash);
	CREATE INDEX idx_devices_seen ON devices (last_seen);
	CREATE TABLE banned_devices (
		kind           TEXT NOT NULL CHECK (kind IN ('id', 'print')),
		hash           BLOB NOT NULL,
		banned_user_id INTEGER NOT NULL,
		banned_name    TEXT NOT NULL,
		expires_at     DATETIME NOT NULL,
		PRIMARY KEY (kind, hash, banned_user_id)
	);
	CREATE INDEX idx_banned_devices_user ON banned_devices (banned_user_id);`,
	3: `ALTER TABLE banned_devices ADD COLUMN ip_hash BLOB NULL`,
	4: `CREATE TABLE karma_events (
		id      INTEGER PRIMARY KEY,
		user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
		event   TEXT NOT NULL,
		at      DATETIME NOT NULL
	);
	CREATE INDEX idx_karma_user_at ON karma_events (user_id, at);
	CREATE INDEX idx_karma_at ON karma_events (at);`,
	5: `ALTER TABLE karma_events ADD COLUMN actor_id INTEGER NULL`,
	// Room lines, most of all messages, have no recipient or photo: indexing
	// only the rows that do skips two of four index writes per line.
	6: `DROP INDEX idx_messages_recipient;
	DROP INDEX idx_messages_media;
	CREATE INDEX idx_messages_recipient ON messages (recipient_id) WHERE recipient_id IS NOT NULL;
	CREATE INDEX idx_messages_media ON messages (media_id) WHERE media_id IS NOT NULL;`,
	7: `ALTER TABLE rooms ADD COLUMN place TEXT NULL;
	CREATE UNIQUE INDEX uniq_room_place ON rooms (place) WHERE place IS NOT NULL;`,
	// SQLite cannot alter a CHECK, and rebuilding users would cascade
	// deletes through every table that points at it. Widening the list of
	// allowed values leaves every stored row valid, so the table's own SQL
	// is edited in place, the way the SQLite docs describe for such
	// changes (sqlite.org/lang_altertable.html, section 7); upgrade then
	// bumps schema_version so every connection reads the new SQL.
	8: `ALTER TABLE users ADD COLUMN hide_city INTEGER NOT NULL DEFAULT 0;
	PRAGMA writable_schema = ON;
	UPDATE sqlite_schema SET sql = replace(sql, '''members'', ''nobody'')', '''members'', ''nobody'', ''women'', ''men'')')
	WHERE type = 'table' AND name = 'users';
	PRAGMA writable_schema = OFF;`,
	9: `CREATE TABLE place_hours (
		place     TEXT NOT NULL,
		hour      INTEGER NOT NULL CHECK (hour BETWEEN 0 AND 23),
		samples   INTEGER NOT NULL,
		people    INTEGER NOT NULL,
		last_slot INTEGER NOT NULL,
		PRIMARY KEY (place, hour)
	) WITHOUT ROWID;`,
	// Staff two-step codes and the attack switches, plus their audit
	// kinds (the CHECK is widened in place, as in 8).
	10: `CREATE TABLE staff_two_step (
		user_id      INTEGER PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
		secret       TEXT NOT NULL,
		turned_on_at DATETIME NULL,
		last_step    INTEGER NOT NULL DEFAULT 0
	);
	CREATE TABLE switches (
		name       TEXT PRIMARY KEY,
		off        INTEGER NOT NULL,
		changed_by INTEGER NULL REFERENCES users (id) ON DELETE SET NULL,
		changed_at DATETIME NOT NULL
	);
	PRAGMA writable_schema = ON;
	UPDATE sqlite_schema SET sql = replace(sql, '''open_room'', ''rename_room'', ''close_room'')', '''open_room'', ''rename_room'', ''close_room'', ''set_switch'', ''reset_two_step'')')
	WHERE type = 'table' AND name = 'mod_actions';
	PRAGMA writable_schema = OFF;`,
	// Every column that points at users or media gets an index. Deleting a
	// row makes SQLite find the rows pointing at it (ON DELETE SET NULL),
	// and without an index that is a full scan per deleted row: with 200,000
	// accounts, deleting 2,000 guests took 12 s and 2,000 photos 46 s, all
	// under the write lock; with these, 47 ms and 8 ms
	// (docs/perf/database-indexes.md). Partial indexes hold only rows that
	// point somewhere, so they cost almost nothing on insert. The muted and
	// banned ones serve the desk's lists.
	11: `CREATE INDEX IF NOT EXISTS idx_users_photo ON users (photo_media_id) WHERE photo_media_id IS NOT NULL;
	CREATE INDEX IF NOT EXISTS idx_users_muted ON users (muted_until) WHERE muted_until IS NOT NULL;
	CREATE INDEX IF NOT EXISTS idx_users_banned ON users (banned_until) WHERE banned_until IS NOT NULL;
	CREATE INDEX IF NOT EXISTS idx_reports_target_user ON reports (target_user_id) WHERE target_user_id IS NOT NULL;
	CREATE INDEX IF NOT EXISTS idx_reports_handled_by ON reports (handled_by) WHERE handled_by IS NOT NULL;
	CREATE INDEX IF NOT EXISTS idx_mod_actions_actor ON mod_actions (actor_id) WHERE actor_id IS NOT NULL;
	CREATE INDEX IF NOT EXISTS idx_rooms_created_by ON rooms (created_by) WHERE created_by IS NOT NULL;
	CREATE INDEX IF NOT EXISTS idx_banned_media_hashes_by ON banned_media_hashes (created_by) WHERE created_by IS NOT NULL;
	CREATE INDEX IF NOT EXISTS idx_banned_words_by ON banned_words (created_by) WHERE created_by IS NOT NULL;
	CREATE INDEX IF NOT EXISTS idx_ip_bans_by ON ip_bans (created_by) WHERE created_by IS NOT NULL;
	CREATE INDEX IF NOT EXISTS idx_switches_by ON switches (changed_by) WHERE changed_by IS NOT NULL;`,
	// Rooms each person left or joined, so a restart keeps them.
	12: `CREATE TABLE IF NOT EXISTS room_choices (
		user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
		room_id INTEGER NOT NULL REFERENCES rooms (id) ON DELETE CASCADE,
		joined  INTEGER NOT NULL,
		PRIMARY KEY (user_id, room_id)
	) WITHOUT ROWID;
	CREATE INDEX IF NOT EXISTS idx_room_choices_room ON room_choices (room_id);`,
}

// DefaultMaxConns sizes the pool. WAL lets readers run beside the one
// writer; more connections than this only queue on SQLite's write lock.
const DefaultMaxConns = 8

// driverName is mattn's driver with Drift's per-connection settings.
const driverName = "sqlite3_drift"

var registerOnce sync.Once

// connPragmas run on every new connection. The DSN cannot set these.
//   - temp_store=MEMORY: sorts and temporary tables never touch the disk.
//   - mmap_size=0: in WAL mode a page-cache hit beats an mmap read, which
//     also probes the WAL index (optimize skill, techniques.md §3).
//   - wal_autocheckpoint=0: checkpoints run on their own goroutine
//     (RunCheckpoints), so no write waits for one.
const connPragmas = `PRAGMA temp_store = MEMORY; PRAGMA mmap_size = 0; PRAGMA wal_autocheckpoint = 0;`

func register() {
	sql.Register(driverName, &sqlite3.SQLiteDriver{
		ConnectHook: func(c *sqlite3.SQLiteConn) error {
			_, err := c.Exec(connPragmas, nil)
			return err
		},
	})
}

type Config struct {
	// Path is the database file. It is made, with the schema, if missing.
	Path string
	// MaxConns caps the pool; zero means DefaultMaxConns.
	MaxConns int
}

// Open opens (and on first use, creates) the database. The settings are the
// ones the fastest one-box servers use (optimize skill, techniques.md §4):
//   - WAL with synchronous=NORMAL: a commit is one append to the log, with
//     no fsync; a power cut can lose the last commits, never corrupt the file.
//   - _txlock=immediate: every transaction takes the write lock when it
//     begins, so two transactions never deadlock trying to upgrade, and a
//     read-then-write transaction is as safe as MySQL's SELECT ... FOR UPDATE.
//   - busy_timeout: a writer waits up to 5 s for the lock instead of failing.
//   - a 64 MB page cache per connection, and foreign keys on.
func Open(ctx context.Context, cfg Config) (*sql.DB, error) {
	registerOnce.Do(register)
	q := url.Values{}
	q.Set("_journal_mode", "WAL")
	q.Set("_synchronous", "NORMAL")
	q.Set("_busy_timeout", "5000")
	q.Set("_foreign_keys", "on")
	q.Set("_txlock", "immediate")
	q.Set("_cache_size", "-65536") // KiB, so 64 MB
	db, err := sql.Open(driverName, "file:"+cfg.Path+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	conns := cfg.MaxConns
	if conns <= 0 {
		conns = DefaultMaxConns
	}
	// Connections are never closed for age: each one keeps its page cache
	// warm, and the statements Stmts prepared on it.
	db.SetMaxOpenConns(conns)
	db.SetMaxIdleConns(conns)
	if err := migrate(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// migrate loads schema.sql into an empty database, or runs the upgrades
// an older one needs.
func migrate(ctx context.Context, db *sql.DB) error {
	var version int
	if err := db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version); err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	switch {
	case version == schemaVersion:
		return nil
	case version > 0 && version < schemaVersion:
		return upgrade(ctx, db, version)
	case version != 0:
		return fmt.Errorf("database has schema version %d, this build knows %d", version, schemaVersion)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin schema: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, schema); err != nil {
		return fmt.Errorf("load schema: %w", err)
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`PRAGMA user_version = %d`, schemaVersion)); err != nil {
		return fmt.Errorf("set schema version: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit schema: %w", err)
	}
	slog.Info("database created", "version", schemaVersion)
	return nil
}

// upgrade runs the upgrades from version to schemaVersion in one
// transaction, so a failed step leaves the database as it was.
func upgrade(ctx context.Context, db *sql.DB, version int) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin upgrade: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	for v := version; v < schemaVersion; v++ {
		if _, err := tx.ExecContext(ctx, upgrades[v]); err != nil {
			return fmt.Errorf("upgrade schema from %d: %w", v, err)
		}
	}
	if err := bumpSchemaCookie(ctx, tx); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`PRAGMA user_version = %d`, schemaVersion)); err != nil {
		return fmt.Errorf("set schema version: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit upgrade: %w", err)
	}
	slog.Info("database upgraded", "from", version, "to", schemaVersion)
	return nil
}

// bumpSchemaCookie raises PRAGMA schema_version by one. An upgrade that
// edits sqlite_schema directly is otherwise invisible to the connection
// that ran it, which keeps its parsed copy of the old schema.
func bumpSchemaCookie(ctx context.Context, tx *sql.Tx) error {
	var cookie int
	if err := tx.QueryRowContext(ctx, `PRAGMA schema_version`).Scan(&cookie); err != nil {
		return fmt.Errorf("read schema cookie: %w", err)
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`PRAGMA schema_version = %d`, cookie+1)); err != nil {
		return fmt.Errorf("bump schema cookie: %w", err)
	}
	return nil
}

// checkpointFrames is how big the log may grow before a checkpoint copies
// it back into the database: 4,096 pages of 4 KB, 16 MB.
const checkpointFrames = 4096

// RunCheckpoints copies the write-ahead log back into the database on its
// own connection until ctx ends. Automatic checkpoints are off, so a write
// never waits for this fsync. A PASSIVE checkpoint never waits for readers
// or the writer; it copies what it can and the next round does the rest.
func RunCheckpoints(ctx context.Context, db *sql.DB, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			checkpoint(context.Background(), db, "TRUNCATE")
			return
		case <-t.C:
			checkpoint(ctx, db, "PASSIVE")
		}
	}
}

// checkpoint runs one checkpoint of the given mode. A log far past the
// limit (a long-running reader kept PASSIVE from finishing) gets a RESTART,
// which waits for readers once so the log can start over.
func checkpoint(ctx context.Context, db *sql.DB, mode string) {
	var busy, logFrames, done int
	err := db.QueryRowContext(ctx, `PRAGMA wal_checkpoint(`+mode+`)`).Scan(&busy, &logFrames, &done)
	if err != nil {
		if ctx.Err() == nil {
			slog.Warn("checkpoint", "mode", mode, "err", err)
		}
		return
	}
	if mode == "PASSIVE" && logFrames > 16*checkpointFrames {
		checkpoint(ctx, db, "RESTART")
	}
}

// Time is t as the database stores it: UTC, to the second, in the format
// of CURRENT_TIMESTAMP. Times are compared as text, so every time written
// must go through this.
func Time(t time.Time) string {
	return t.UTC().Format(time.DateTime)
}

// NullTime is Time for an optional time: nil stays NULL.
func NullTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return Time(*t)
}

// SecondsAgo is SQL for "now minus ? seconds" in the stored time format;
// pass the number of seconds as the argument.
const SecondsAgo = `datetime('now', '-' || ? || ' seconds')`

// IsDuplicateKey reports a UNIQUE or PRIMARY KEY conflict.
func IsDuplicateKey(err error) bool {
	var se sqlite3.Error
	return errors.As(err, &se) &&
		(se.ExtendedCode == sqlite3.ErrConstraintUnique || se.ExtendedCode == sqlite3.ErrConstraintPrimaryKey)
}

// IsDuplicateKeyOn reports a UNIQUE conflict on the named column
// ("users.member_key").
func IsDuplicateKeyOn(err error, column string) bool {
	return IsDuplicateKey(err) && strings.Contains(err.Error(), column)
}

// In builds "(?, ?, ...)" and its args for a non-empty slice.
func In[T any](vals []T) (string, []any) {
	args := make([]any, len(vals))
	for i, v := range vals {
		args[i] = v
	}
	return "(" + strings.TrimSuffix(strings.Repeat("?, ", len(vals)), ", ") + ")", args
}

// Collect scans a single-column result set.
func Collect[T any](ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, query string, args ...any) ([]T, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []T
	for rows.Next() {
		var v T
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// TimePtr converts a nullable time for scanning targets.
func TimePtr(t sql.NullTime) *time.Time {
	if !t.Valid {
		return nil
	}
	return &t.Time
}
