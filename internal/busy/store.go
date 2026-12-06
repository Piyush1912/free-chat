package busy

import (
	"context"
	"database/sql"
	"fmt"
)

// SQLiteStore keeps the samples in the place_hours table.
type SQLiteStore struct {
	db *sql.DB
}

func NewStore(db *sql.DB) *SQLiteStore { return &SQLiteStore{db: db} }

// Record adds one sample taken in slot (whole hours since the Unix epoch,
// so slot%24 is the UTC hour) with counts, the people in each place room
// now. Every place sampled before gets a sample too, of zero when it has
// no room open now: an empty room closes, and leaving its quiet hours out
// would make every place look busy. A slot already sampled (the server
// restarted within the hour) is skipped, so no hour counts twice. It is
// one transaction: one write to the database an hour.
func (s *SQLiteStore) Record(ctx context.Context, slot int64, counts map[string]int) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin busy sample: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	sampled, err := isSampled(ctx, tx, slot)
	if err != nil || sampled {
		return err
	}
	if err := addEmptySample(ctx, tx, slot); err != nil {
		return err
	}
	if err := addCounts(ctx, tx, slot, counts); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit busy sample: %w", err)
	}
	return nil
}

// isSampled reports whether slot, or a later one, already has its sample.
func isSampled(ctx context.Context, tx *sql.Tx, slot int64) (bool, error) {
	var last int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(last_slot), -1) FROM place_hours`).Scan(&last); err != nil {
		return false, fmt.Errorf("read last busy sample: %w", err)
	}
	return last >= slot, nil
}

// addEmptySample gives every known place a sample of zero people for
// slot's hour, so addCounts only has to add people.
func addEmptySample(ctx context.Context, tx *sql.Tx, slot int64) error {
	hour := slot % hoursPerDay
	if _, err := tx.ExecContext(ctx, `
		UPDATE place_hours SET samples = samples + 1, last_slot = ?2 WHERE hour = ?1`, hour, slot); err != nil {
		return fmt.Errorf("add busy sample: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT OR IGNORE INTO place_hours (place, hour, samples, people, last_slot)
		SELECT DISTINCT place, ?1, 1, 0, ?2 FROM place_hours`, hour, slot); err != nil {
		return fmt.Errorf("add busy sample for new hours: %w", err)
	}
	return nil
}

// addCounts adds each place's people to slot's sample, which
// addEmptySample has already counted. A place never seen before gets its
// first row here.
func addCounts(ctx context.Context, tx *sql.Tx, slot int64, counts map[string]int) error {
	if len(counts) == 0 {
		return nil
	}
	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO place_hours (place, hour, samples, people, last_slot) VALUES (?, ?, 1, ?, ?)
		ON CONFLICT (place, hour) DO UPDATE SET people = people + excluded.people`)
	if err != nil {
		return fmt.Errorf("prepare busy counts: %w", err)
	}
	defer func() { _ = stmt.Close() }()
	hour := slot % hoursPerDay
	for place, n := range counts {
		if _, err := stmt.ExecContext(ctx, place, hour, n, slot); err != nil {
			return fmt.Errorf("add busy count for %s: %w", place, err)
		}
	}
	return nil
}

// Load reads every place's samples.
func (s *SQLiteStore) Load(ctx context.Context) (map[string]Day, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT place, hour, samples, people FROM place_hours`)
	if err != nil {
		return nil, fmt.Errorf("load busy samples: %w", err)
	}
	defer func() { _ = rows.Close() }()
	days := make(map[string]Day)
	for rows.Next() {
		var place string
		var hour int
		var samples, people int64
		if err := rows.Scan(&place, &hour, &samples, &people); err != nil {
			return nil, fmt.Errorf("scan busy sample: %w", err)
		}
		d := days[place]
		d.Samples[hour], d.People[hour] = samples, people
		days[place] = d
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("load busy samples: %w", err)
	}
	return days, nil
}
