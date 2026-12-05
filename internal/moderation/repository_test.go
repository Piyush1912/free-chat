package moderation

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/database/dbtest"
	"github.com/v3danth/free-chat/internal/filter"
)

// recordingDriver is a database/sql driver that accepts every statement
// and keeps the arguments, so a test can check what the repository sends.
type recordingDriver struct {
	mu   sync.Mutex
	args [][]driver.Value
}

func (d *recordingDriver) Open(string) (driver.Conn, error) { return recordingConn{d}, nil }

type recordingConn struct{ d *recordingDriver }

func (c recordingConn) Prepare(string) (driver.Stmt, error) { return recordingStmt(c), nil }
func (recordingConn) Close() error                          { return nil }
func (recordingConn) Begin() (driver.Tx, error)             { return nil, errors.New("no transactions") }

type recordingStmt struct{ d *recordingDriver }

func (recordingStmt) Close() error  { return nil }
func (recordingStmt) NumInput() int { return -1 }
func (s recordingStmt) Exec(args []driver.Value) (driver.Result, error) {
	s.d.mu.Lock()
	defer s.d.mu.Unlock()
	s.d.args = append(s.d.args, args)
	return driver.RowsAffected(1), nil
}
func (recordingStmt) Query([]driver.Value) (driver.Rows, error) { return nil, errors.New("no queries") }

var reportDriver = &recordingDriver{}

func init() { sql.Register("moderation-recording", reportDriver) }

// Evidence must go to the database as text: MySQL refused a binary string
// in a JSON column (error 3144), and every report failed with a 500 until
// it was sent as text. SQLite would store bytes as a BLOB, not JSON text.
func TestCreateReportSendsEvidenceAsText(t *testing.T) {
	db, err := sql.Open("moderation-recording", "")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	reporter, target := uint64(1), uint64(2)
	evidence := json.RawMessage(`{"user":{"id":2}}`)
	err = NewRepository(db).CreateReport(context.Background(), Report{
		ReporterID: &reporter, TargetType: TargetUser, TargetID: 2, TargetUserID: &target,
		Reason: "spam", Evidence: evidence,
	})
	if err != nil {
		t.Fatal(err)
	}
	reportDriver.mu.Lock()
	defer reportDriver.mu.Unlock()
	args := reportDriver.args[len(reportDriver.args)-1]
	if got, ok := args[len(args)-1].(string); !ok || got != string(evidence) {
		t.Fatalf("evidence sent as %T %v, want the JSON text", args[len(args)-1], args[len(args)-1])
	}
}

// TestRepositorySQL covers the statements the move from MySQL rewrote: the
// IP-ban upsert keeps the later end, trusted reports skip new guests, words
// are unique ignoring case, and resolving a target closes its reports once.
func TestRepositorySQL(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	r := NewRepository(db)

	ip := []byte("0123456789abcdef0123456789abcdef")
	later := time.Now().Add(2 * time.Hour)
	if err := r.BanIP(ctx, ip, later, "spam", 0); err != nil {
		t.Fatal(err)
	}
	if err := r.BanIP(ctx, ip, time.Now().Add(time.Hour), "again", 0); err != nil {
		t.Fatal(err)
	}
	bans, err := r.activeIPBans(ctx)
	if err != nil || len(bans) != 1 || !bans[string(ip)].Equal(later.Truncate(time.Second)) {
		t.Fatalf("bans = %v, %v; a shorter ban must not cut a longer one", bans, err)
	}
	if banned, err := r.IsIPBanned(ctx, ip); err != nil || !banned {
		t.Fatalf("IsIPBanned = %v, %v", banned, err)
	}

	if err := r.AddWord(ctx, "scam", filter.Block, 0); err != nil {
		t.Fatal(err)
	}
	if err := r.AddWord(ctx, "SCAM", filter.Mask, 0); !errors.Is(err, ErrWordExists) {
		t.Fatalf("same word in capitals: %v", err)
	}

	old, fresh, target := dbtest.Guest(t, db, "old", 2*time.Hour), dbtest.Guest(t, db, "fresh", time.Minute), dbtest.Guest(t, db, "troll", time.Hour)
	for _, from := range []uint64{old, fresh} {
		rep := Report{ReporterID: &from, TargetType: TargetUser, TargetID: target, TargetUserID: &target, Reason: Reason("spam"), Evidence: []byte(`{}`)}
		if err := r.CreateReport(ctx, rep); err != nil {
			t.Fatal(err)
		}
		if err := r.CreateReport(ctx, rep); !errors.Is(err, ErrAlreadyReported) {
			t.Fatalf("second report: %v", err)
		}
	}
	if n, err := r.CountTrustedOpen(ctx, TargetUser, target, time.Hour); err != nil || n != 1 {
		t.Fatalf("CountTrustedOpen = %d, %v; the guest made a minute ago is not trusted yet", n, err)
	}
	reporters, err := r.ResolveTarget(ctx, TargetUser, target, StatusActioned, 0)
	if err != nil || len(reporters) != 2 {
		t.Fatalf("ResolveTarget = %v, %v", reporters, err)
	}
	if again, _ := r.ResolveTarget(ctx, TargetUser, target, StatusActioned, 0); len(again) != 0 {
		t.Fatalf("resolved twice: %v", again)
	}
	if done, err := r.WasActioned(ctx, TargetUser, target); err != nil || !done {
		t.Fatalf("WasActioned = %v, %v", done, err)
	}
	list, err := r.ListReports(ctx, StatusActioned, 10)
	if err != nil || len(list) != 2 || list[0].HandledAt == nil {
		t.Fatalf("ListReports = %+v, %v", list, err)
	}
}

// GetReport carries who reported, so a dismissal can count against a
// reporter whose reports keep being dismissed (karma.ReportDropped).
func TestGetReportKeepsTheReporter(t *testing.T) {
	ctx := context.Background()
	db := dbtest.Open(t)
	r := NewRepository(db)
	reporter, target := dbtest.Guest(t, db, "kim", time.Hour), dbtest.Guest(t, db, "eve", time.Hour)
	if err := r.CreateReport(ctx, Report{ReporterID: &reporter, TargetType: TargetUser, TargetID: target, TargetUserID: &target, Reason: Reason("spam"), Evidence: []byte(`{}`)}); err != nil {
		t.Fatal(err)
	}
	var id uint64
	if err := db.QueryRow(`SELECT id FROM reports WHERE reporter_id = ?`, reporter).Scan(&id); err != nil {
		t.Fatal(err)
	}
	rep, err := r.GetReport(ctx, id)
	if err != nil || rep.ReporterID == nil || *rep.ReporterID != reporter {
		t.Fatalf("GetReport = %+v, %v; want reporter %d", rep, err, reporter)
	}
}
