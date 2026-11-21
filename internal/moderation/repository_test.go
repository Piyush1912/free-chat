package moderation

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"sync"
	"testing"
)

// recordingDriver is a database/sql driver that accepts every statement
// and keeps the arguments, so a test can check what the repository sends
// without a MySQL server.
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

// MySQL refuses to store a binary string in a JSON column (error 3144), and
// the driver sends []byte as binary. Every report failed with a 500 until
// the evidence was sent as text.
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
