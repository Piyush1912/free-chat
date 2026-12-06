package database_test

import (
	"context"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/database"
	"github.com/v3danth/free-chat/internal/database/dbtest"
)

// TestSchemaAndSettings checks a new file gets the schema once and the
// settings the speed of the app depends on.
func TestSchemaAndSettings(t *testing.T) {
	db := dbtest.Open(t)
	ctx := context.Background()
	for pragma, want := range map[string]string{
		"journal_mode": "wal", "synchronous": "1", "foreign_keys": "1", "temp_store": "2",
		"mmap_size": "0", "wal_autocheckpoint": "0", "user_version": "13", "cache_size": "-65536",
	} {
		var got string
		if err := db.QueryRowContext(ctx, "PRAGMA "+pragma).Scan(&got); err != nil {
			t.Fatal(pragma, err)
		}
		if got != want {
			t.Errorf("PRAGMA %s = %s, want %s", pragma, got, want)
		}
	}
	var main string
	if err := db.QueryRowContext(ctx, `SELECT name FROM rooms WHERE id = 1 AND is_live`).Scan(&main); err != nil || main != "Main Room" {
		t.Fatalf("main room = %q, %v", main, err)
	}
}

// TestTimeIsUTCText checks times compare correctly as text whatever the
// machine's time zone: a ban that ends in an hour is still running.
func TestTimeIsUTCText(t *testing.T) {
	old := time.Local
	time.Local = time.FixedZone("IST", 5*3600+1800)
	t.Cleanup(func() { time.Local = old })

	db := dbtest.Open(t)
	ctx := context.Background()
	soon, past := time.Now().Add(time.Hour), time.Now().Add(-time.Hour)
	var running, ended bool
	err := db.QueryRowContext(ctx, `SELECT ? > CURRENT_TIMESTAMP, ? > CURRENT_TIMESTAMP`,
		database.Time(soon), database.Time(past)).Scan(&running, &ended)
	if err != nil || !running || ended {
		t.Fatalf("running=%v ended=%v err=%v; times must be stored as UTC text", running, ended, err)
	}
	var recent bool
	if err := db.QueryRowContext(ctx, `SELECT ? >= `+database.SecondsAgo, database.Time(time.Now().Add(-30*time.Second)), 60).Scan(&recent); err != nil || !recent {
		t.Fatalf("SecondsAgo: recent=%v err=%v", recent, err)
	}
}

// A database made by the version before gets the new column and keeps
// its rows, rather than refusing to start.
func TestUpgradeFromVersion1(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "drift.db")
	db, err := database.Open(ctx, database.Config{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO users (kind, name, name_key, gender, age) VALUES ('guest', 'ravi', 'ravi', 'male', 30)`,
		`ALTER TABLE media DROP COLUMN duration_ms`,
		`DROP TABLE devices`,
		`DROP TABLE banned_devices`,
		`DROP TABLE karma_events`,
		`DROP INDEX uniq_room_place`,
		`ALTER TABLE rooms DROP COLUMN place`,
		`ALTER TABLE users DROP COLUMN hide_city`,
		`DROP TABLE place_hours`,
		`DROP TABLE staff_two_step`,
		`DROP TABLE switches`,
		`PRAGMA user_version = 1`,
	} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatal(q, err)
		}
	}
	db.Close()

	db, err = database.Open(ctx, database.Config{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var version, users, durations int
	if err := db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version); err != nil || version != 13 {
		t.Fatalf("version = %d, %v", version, err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&users); err != nil || users != 1 {
		t.Fatalf("users = %d, %v: the upgrade must keep rows", users, err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(duration_ms) FROM media`).Scan(&durations); err != nil {
		t.Fatalf("duration_ms column missing: %v", err)
	}
}

// A version 8 database learns the women and men knock settings and the
// city setting. One connection, so the one that ran the upgrade must see
// the new CHECK too, not only connections opened after it.
func TestUpgradeWidensKnocksFrom(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "drift.db")
	db, err := database.Open(ctx, database.Config{Path: path, MaxConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`ALTER TABLE users DROP COLUMN hide_city`,
		`PRAGMA writable_schema = ON`,
		`UPDATE sqlite_schema SET sql = replace(sql, ', ''women'', ''men'')', ')') WHERE name = 'users'`,
		`PRAGMA writable_schema = OFF`,
		`DROP TABLE place_hours`,
		`DROP TABLE staff_two_step`,
		`DROP TABLE switches`,
		`PRAGMA user_version = 8`,
	} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatal(q, err)
		}
	}
	db.Close()

	db, err = database.Open(ctx, database.Config{Path: path, MaxConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	insert := `INSERT INTO users (kind, name, name_key, gender, age, knocks_from, hide_city) VALUES ('guest', ?, ?, 'female', 30, ?, 1)`
	for _, p := range []string{"women", "men"} {
		if _, err := db.ExecContext(ctx, insert, p, p, p); err != nil {
			t.Fatalf("knocks_from %s after the upgrade: %v", p, err)
		}
	}
	if _, err := db.ExecContext(ctx, insert, "x", "x", "friends"); err == nil {
		t.Fatal("the CHECK must still refuse an unknown policy")
	}
	var ok string
	if err := db.QueryRowContext(ctx, `PRAGMA integrity_check`).Scan(&ok); err != nil || ok != "ok" {
		t.Fatalf("integrity_check = %q, %v", ok, err)
	}
}

// A version 9 database gets the busy-hours table and keeps its rows.
func TestUpgradeAddsPlaceHours(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "drift.db")
	db, err := database.Open(ctx, database.Config{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO users (kind, name, name_key, gender, age) VALUES ('guest', 'ravi', 'ravi', 'male', 30)`,
		`DROP TABLE place_hours`,
		`DROP TABLE staff_two_step`,
		`DROP TABLE switches`,
		`PRAGMA user_version = 9`,
	} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatal(q, err)
		}
	}
	db.Close()

	db, err = database.Open(ctx, database.Config{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, `INSERT INTO place_hours (place, hour, samples, people, last_slot) VALUES ('IN', 5, 1, 3, 100)`); err != nil {
		t.Fatalf("place_hours after the upgrade: %v", err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO place_hours (place, hour, samples, people, last_slot) VALUES ('IN', 24, 1, 3, 100)`); err == nil {
		t.Fatal("the CHECK must refuse an hour past 23")
	}
	var users int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&users); err != nil || users != 1 {
		t.Fatalf("users = %d, %v: the upgrade must keep rows", users, err)
	}
}

// Stmts gives the same answers as plain queries, also for text past the
// cache's limit, and reports a bad query's error from the plain call.
func TestStmts(t *testing.T) {
	db := dbtest.Open(t)
	ctx := context.Background()
	id := dbtest.Guest(t, db, "ravi", time.Minute)
	s := database.NewStmts(db)
	for range 3 {
		var name string
		if err := s.QueryRowContext(ctx, `SELECT name FROM users WHERE id = ?`, id).Scan(&name); err != nil || name != "ravi" {
			t.Fatalf("name = %q, %v", name, err)
		}
	}
	for i := range 300 { // past maxStmts: the rest run unprepared
		var n int
		if err := s.QueryRowContext(ctx, `SELECT `+strconv.Itoa(i)+` + ?`, 1).Scan(&n); err != nil || n != i+1 {
			t.Fatalf("query %d = %d, %v", i, n, err)
		}
	}
	if _, err := s.ExecContext(ctx, `UPDATE nowhere SET x = 1`); err == nil {
		t.Fatal("a bad query must report its error")
	}
}

// A version 10 database gets the two-step and switches tables, and its
// audit log accepts their actions.
func TestUpgradeAddsTwoStepAndSwitches(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "drift.db")
	db, err := database.Open(ctx, database.Config{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO users (kind, name, name_key, gender, age) VALUES ('guest', 'ravi', 'ravi', 'male', 30)`,
		`DROP TABLE staff_two_step`,
		`DROP TABLE switches`,
		`PRAGMA writable_schema = ON`,
		`UPDATE sqlite_schema SET sql = replace(sql, ', ''set_switch'', ''reset_two_step''', '') WHERE name = 'mod_actions'`,
		`PRAGMA writable_schema = OFF`,
		`PRAGMA user_version = 10`,
	} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatal(q, err)
		}
	}
	db.Close()

	db, err = database.Open(ctx, database.Config{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range []string{
		`INSERT INTO switches (name, off, changed_at) VALUES ('signups', 1, CURRENT_TIMESTAMP)`,
		`INSERT INTO staff_two_step (user_id, secret) VALUES (1, 'ABC')`,
		`INSERT INTO mod_actions (action, detail) VALUES ('set_switch', 'signups off')`,
		`INSERT INTO mod_actions (action, target_user_id) VALUES ('reset_two_step', 1)`,
	} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s after the upgrade: %v", q, err)
		}
	}
}

// Every column that points at another table must lead an index: deleting
// the row it points at otherwise scans the whole table once per deleted
// row (docs/perf/database-indexes.md; 2,000 guests took 12 s).
func TestEveryForeignKeyIsIndexed(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, database.Config{Path: filepath.Join(t.TempDir(), "drift.db")})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tables, err := database.Collect[string](ctx, db, `SELECT name FROM sqlite_schema WHERE type = 'table' AND name NOT LIKE 'sqlite_%'`)
	if err != nil {
		t.Fatal(err)
	}
	for _, table := range tables {
		leading, err := database.Collect[string](ctx, db, `
			SELECT ii.name FROM pragma_index_list(?1) il, pragma_index_info(il.name) ii WHERE ii.seqno = 0
			UNION SELECT name FROM pragma_table_info(?1) WHERE pk = 1`, table)
		if err != nil {
			t.Fatal(err)
		}
		fks, err := database.Collect[string](ctx, db, `SELECT "from" FROM pragma_foreign_key_list(?)`, table)
		if err != nil {
			t.Fatal(err)
		}
		for _, col := range fks {
			if !slices.Contains(leading, col) {
				t.Errorf("%s.%s points at another table but no index starts with it", table, col)
			}
		}
	}
}
