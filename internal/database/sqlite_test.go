package database_test

import (
	"context"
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
		"mmap_size": "0", "wal_autocheckpoint": "0", "user_version": "1", "cache_size": "-65536",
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
