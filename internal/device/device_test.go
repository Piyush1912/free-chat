package device

import (
	"context"
	"crypto/sha256"
	"strings"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/database"
	"github.com/v3danth/free-chat/internal/database/dbtest"
)

func testHash(s string) []byte {
	sum := sha256.Sum256([]byte("key:" + s))
	return sum[:]
}

var (
	browserA = "5b0c6f3e-1d2a-4c8e-9f00-aaaaaaaaaaaa"
	browserB = "5b0c6f3e-1d2a-4c8e-9f00-bbbbbbbbbbbb"
	phone    = strings.Repeat("ab", 32) // a print: 64 hex digits
	laptop   = strings.Repeat("cd", 32)
)

func TestParseSignalsIgnoresBadValues(t *testing.T) {
	if s := ParseSignals(testHash, browserA, phone); len(s[KindID]) == 0 || len(s[KindPrint]) == 0 {
		t.Fatalf("good values: %v", s)
	}
	for _, tc := range []struct{ id, print string }{
		{"", ""}, {"short", "nothex"}, {strings.Repeat("x", 65), phone[:63]}, {"has space in it ok", phone + "00"}, {"semi;colon-0123456", "<script>"},
	} {
		if s := ParseSignals(testHash, tc.id, tc.print); len(s) != 0 {
			t.Errorf("ParseSignals(%q, %q) = %v, want nothing", tc.id, tc.print, s)
		}
	}
	if a, b := ParseSignals(testHash, browserA, ""), ParseSignals(testHash, browserA, ""); string(a[KindID]) != string(b[KindID]) {
		t.Error("the same browser must hash the same way")
	}
}

// suspectsBy lists who is suspected of being whom, as "name:banned:signal".
func suspectsBy(t *testing.T, r *Repository) []string {
	t.Helper()
	list, err := r.Suspects(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, s := range list {
		out = append(out, s.Name+":"+s.BannedName+":"+string(s.Kind))
	}
	return out
}

func TestSuspects(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	r := NewRepository(db)
	troll := dbtest.Guest(t, db, "troll", time.Hour)
	again := dbtest.Guest(t, db, "again", 0)
	lookalike := dbtest.Guest(t, db, "lookalike", 0)
	stranger := dbtest.Guest(t, db, "stranger", 0)
	seen := func(user uint64, id, print string) {
		if err := r.Seen(ctx, user, ParseSignals(testHash, id, print)); err != nil {
			t.Fatal(err)
		}
	}
	seen(troll, browserA, phone)
	seen(again, browserA, phone)     // the same browser, back after the ban
	seen(lookalike, browserB, phone) // another browser, the same phone model
	seen(stranger, browserB, laptop)
	if got := suspectsBy(t, r); len(got) != 0 {
		t.Fatalf("before any ban: %v", got)
	}

	ban := func(user uint64, name string) {
		until := time.Now().Add(24 * time.Hour)
		if _, err := db.ExecContext(ctx, `UPDATE users SET banned_until = ? WHERE id = ?`, database.Time(until), user); err != nil {
			t.Fatal(err)
		}
		if err := r.Ban(ctx, user, name, nil, until); err != nil {
			t.Fatal(err)
		}
	}
	ban(troll, "troll")
	got := strings.Join(suspectsBy(t, r), " ")
	for _, want := range []string{"again:troll:id", "lookalike:troll:print"} {
		if !strings.Contains(got, want) {
			t.Errorf("suspects %q, missing %q", got, want)
		}
	}
	if strings.Contains(got, "stranger") || strings.Contains(got, "troll:troll") {
		t.Errorf("suspects %q: a stranger, or the banned account itself", got)
	}

	t.Run("a banned guest deleted by the janitor still leaves the signal", func(t *testing.T) {
		if _, err := db.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, troll); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(suspectsBy(t, r), " "); !strings.Contains(got, "again:troll:id") {
			t.Fatalf("after deleting the banned account: %q", got)
		}
	})

	t.Run("an account banned itself is not listed", func(t *testing.T) {
		ban(again, "again")
		if got := strings.Join(suspectsBy(t, r), " "); strings.Contains(got, "again:troll") {
			t.Fatalf("%q", got)
		}
	})

	t.Run("unban clears the signal", func(t *testing.T) {
		if err := r.Unban(ctx, troll); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(suspectsBy(t, r), " "); strings.Contains(got, ":troll:") {
			t.Fatalf("after unban: %q", got)
		}
	})
}

func TestPurge(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	r := NewRepository(db)
	old, fresh := dbtest.Guest(t, db, "old", 0), dbtest.Guest(t, db, "fresh", 0)
	for _, u := range []uint64{old, fresh} {
		if err := r.Seen(ctx, u, ParseSignals(testHash, browserA, phone)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.ExecContext(ctx, `UPDATE devices SET last_seen = ? WHERE user_id = ?`, database.Time(time.Now().Add(-30*24*time.Hour)), old); err != nil {
		t.Fatal(err)
	}
	if err := r.Ban(ctx, fresh, "fresh", nil, time.Now().Add(-time.Minute)); err != nil { // a ban already over
		t.Fatal(err)
	}
	if err := r.Purge(ctx, time.Now().Add(-7*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	var devices, banned int
	if err := db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM devices WHERE user_id = ?), (SELECT COUNT(*) FROM banned_devices)`, old).Scan(&devices, &banned); err != nil {
		t.Fatal(err)
	}
	if devices != 0 || banned != 0 {
		t.Fatalf("after purge: %d stale devices, %d ended bans", devices, banned)
	}
}

// Match bans on the same browser, or a similar device on the banned
// account's own network; a similar device elsewhere, or an ended ban,
// matches nothing.
func TestMatch(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	r := NewRepository(db)
	troll := dbtest.Guest(t, db, "troll", time.Hour)
	home, cafe := testHash("ip:home"), testHash("ip:cafe")
	if err := r.Seen(ctx, troll, ParseSignals(testHash, browserA, phone)); err != nil {
		t.Fatal(err)
	}
	until := time.Now().Add(24 * time.Hour).Truncate(time.Second)
	if err := r.Ban(ctx, troll, "troll", home, until); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name      string
		id, print string
		ip        []byte
		want      Kind // "" for no match
	}{
		{"the same browser, anywhere", browserA, laptop, cafe, KindID},
		{"a similar device at home", browserB, phone, home, KindPrint},
		{"a similar device elsewhere", browserB, phone, cafe, ""},
		{"a similar device, network unknown", browserB, phone, nil, ""},
		{"a different device at home", browserB, laptop, home, ""},
		{"nothing sent", "", "", home, ""},
	} {
		m, found, err := r.Match(ctx, ParseSignals(testHash, tc.id, tc.print), tc.ip)
		if err != nil {
			t.Fatal(err)
		}
		got := Kind("")
		if found {
			got = m.Kind
			if m.BannedName != "troll" || !m.Until.Equal(until) {
				t.Errorf("%s: matched %+v", tc.name, m)
			}
		}
		if got != tc.want {
			t.Errorf("%s: matched %q, want %q", tc.name, got, tc.want)
		}
	}
	if err := r.Ban(ctx, troll, "troll", home, time.Now().Add(-time.Second)); err != nil { // the ban ends
		t.Fatal(err)
	}
	if _, found, _ := r.Match(ctx, ParseSignals(testHash, browserA, ""), nil); found {
		t.Error("an ended ban still matches")
	}
}
