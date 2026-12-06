// Package janitor enforces retention: old messages and letters, guests who
// left long ago (with their image files), and expired IP bans.
package janitor

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	"github.com/v3danth/free-chat/internal/database"
	"github.com/v3danth/free-chat/internal/device"
	"github.com/v3danth/free-chat/internal/id"
	"github.com/v3danth/free-chat/internal/karma"
)

const purgeBatch = 5000

type Store interface {
	// PurgeMessages deletes up to batch messages with id < cutoff.
	PurgeMessages(ctx context.Context, cutoff uint64, batch int) (int64, error)
	// ExpireGuests deletes guests last seen before cutoff and returns their
	// ids and the file keys of their images, whose rows the delete cascades away.
	ExpireGuests(ctx context.Context, cutoff time.Time, online []uint64) (guests []uint64, keys []string, err error)
	PurgeExpiredIPBans(ctx context.Context) (int64, error)
	// PurgeDevices forgets device signals not seen since cutoff, and device
	// bans that have ended (internal/device).
	PurgeDevices(ctx context.Context, cutoff time.Time) error
	// PurgeKarma forgets karma events older than karma.Window.
	PurgeKarma(ctx context.Context) error
	// PurgeLetters deletes letters written before cutoff, delivered or not.
	PurgeLetters(ctx context.Context, cutoff uint64) (int64, error)
	// PurgeViews forgets who opened view-once images in messages before cutoff.
	PurgeViews(ctx context.Context, cutoff uint64) (int64, error)
	// PurgeOriginals deletes unblurred originals made before cutoff, with
	// their blurred copies, and returns every file key the delete removed.
	PurgeOriginals(ctx context.Context, cutoff time.Time) ([]string, error)
}

type Files interface {
	DeleteFiles(key string)
}

// Live is the chat hub: who is online, and its in-memory room history,
// which must forget what the sweep deletes.
type Live interface {
	OnlineIDs() []uint64
	Forget(beforeID uint64, senders []uint64)
}

type Config struct {
	Retention time.Duration
	Interval  time.Duration
}

// Run sweeps every cfg.Interval until ctx is cancelled.
func Run(ctx context.Context, store Store, files Files, online Live, cfg Config) {
	slog.Info("janitor started", "retention", cfg.Retention, "interval", cfg.Interval)
	ticker := time.NewTicker(cfg.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			Sweep(ctx, store, files, online, cfg.Retention, time.Now())
		}
	}
}

func Sweep(ctx context.Context, store Store, files Files, online Live, retention time.Duration, now time.Time) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	cutoff := now.Add(-retention)

	// Ids are time-ordered, so retention is a primary-key range delete,
	// done in batches to keep each transaction small.
	var purged int64
	for {
		n, err := store.PurgeMessages(ctx, id.Floor(cutoff), purgeBatch)
		if err != nil {
			slog.Error("janitor purge messages", "err", err)
			break
		}
		purged += n
		if n < purgeBatch {
			break
		}
	}

	guests, keys, err := store.ExpireGuests(ctx, cutoff, online.OnlineIDs())
	if err != nil {
		slog.Error("janitor expire guests", "err", err)
	}
	for _, k := range keys {
		files.DeleteFiles(k)
	}
	online.Forget(id.Floor(cutoff), guests)

	if _, err := store.PurgeExpiredIPBans(ctx); err != nil {
		slog.Error("janitor purge ip bans", "err", err)
	}
	if err := store.PurgeDevices(ctx, cutoff); err != nil {
		slog.Error("janitor purge devices", "err", err)
	}
	if err := store.PurgeKarma(ctx); err != nil {
		slog.Error("janitor purge karma", "err", err)
	}
	if _, err := store.PurgeLetters(ctx, id.Floor(cutoff)); err != nil {
		slog.Error("janitor purge letters", "err", err)
	}
	if _, err := store.PurgeViews(ctx, id.Floor(cutoff)); err != nil {
		slog.Error("janitor purge views", "err", err)
	}
	// Originals behind blurred photos are the most sensitive files on disk
	// (they are stored unencrypted), so they never outlive the retention.
	originals, err := store.PurgeOriginals(ctx, cutoff)
	if err != nil {
		slog.Error("janitor purge originals", "err", err)
	}
	for _, k := range originals {
		files.DeleteFiles(k)
	}
	if purged > 0 || len(keys) > 0 || len(originals) > 0 {
		slog.Info("janitor purged", "messages", purged, "guest_images", len(keys), "blurred_originals", len(originals))
	}
}

// UserStore deletes one account (SQLiteStore).
type UserStore interface {
	DeleteUser(ctx context.Context, userID uint64) (keys []string, err error)
}

// Accounts removes an account at its owner's request (auth.AccountRemover)
// the way the sweep removes a guest who left long ago: the row and all
// that cascades from it, the image files, and their lines in the rooms'
// in-memory history.
type Accounts struct {
	Store UserStore
	Files Files
	Live  Live
}

func (a Accounts) Remove(ctx context.Context, userID uint64) error {
	keys, err := a.Store.DeleteUser(ctx, userID)
	if err != nil {
		return fmt.Errorf("delete user %d: %w", userID, err)
	}
	for _, k := range keys {
		a.Files.DeleteFiles(k)
	}
	a.Live.Forget(0, []uint64{userID})
	return nil
}

// SQLiteStore implements Store.
type SQLiteStore struct {
	db *sql.DB
}

func NewSQLiteStore(db *sql.DB) *SQLiteStore { return &SQLiteStore{db: db} }

func (s *SQLiteStore) PurgeMessages(ctx context.Context, cutoff uint64, batch int) (int64, error) {
	return database.Affected(s.db.ExecContext(ctx, `DELETE FROM messages WHERE id IN (SELECT id FROM messages WHERE id < ? ORDER BY id LIMIT ?)`, cutoff, batch))
}

// ExpireGuests finds guests gone past cutoff and deletes them with
// deleteUsers, in one transaction.
func (s *SQLiteStore) ExpireGuests(ctx context.Context, cutoff time.Time, online []uint64) ([]uint64, []string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback()

	query := `SELECT id FROM users WHERE kind = 'guest' AND last_seen_at < ?`
	args := []any{database.Time(cutoff)}
	if len(online) > 0 {
		in, ids := database.In(online)
		query += ` AND id NOT IN ` + in
		args = append(args, ids...)
	}
	guests, err := database.Collect[uint64](ctx, tx, query+` LIMIT 1000`, args...)
	if err != nil || len(guests) == 0 {
		return nil, nil, err
	}

	keys, err := deleteUsers(ctx, tx, guests)
	if err != nil {
		return nil, nil, err
	}
	return guests, keys, tx.Commit()
}

// DeleteUser deletes one account, as ExpireGuests deletes old guests, and
// returns the file keys of its images.
func (s *SQLiteStore) DeleteUser(ctx context.Context, userID uint64) ([]string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	keys, err := deleteUsers(ctx, tx, []uint64{userID})
	if err != nil {
		return nil, err
	}
	return keys, tx.Commit()
}

// deleteUsers reads the image keys of users and deletes the users inside
// tx, which holds the write lock from the start, so no key is lost to the
// cascade that takes their media rows, messages, letters and blocks.
func deleteUsers(ctx context.Context, tx *sql.Tx, users []uint64) ([]string, error) {
	in, ids := database.In(users)
	keys, err := database.Collect[string](ctx, tx, `SELECT file_key FROM media WHERE owner_id IN `+in, ids...)
	if err != nil {
		return nil, fmt.Errorf("read image keys: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id IN `+in, ids...); err != nil {
		return nil, fmt.Errorf("delete users: %w", err)
	}
	return keys, nil
}

func (s *SQLiteStore) PurgeLetters(ctx context.Context, cutoff uint64) (int64, error) {
	return database.Affected(s.db.ExecContext(ctx, `DELETE FROM letters WHERE id < ?`, cutoff))
}

func (s *SQLiteStore) PurgeViews(ctx context.Context, cutoff uint64) (int64, error) {
	return database.Affected(s.db.ExecContext(ctx, `DELETE FROM message_views WHERE message_id < ?`, cutoff))
}

// PurgeOriginals reads the keys and deletes in one transaction, which
// holds the write lock from the start, so no key is lost to the cascade onto blurred copies. An
// original someone still uses as their profile photo is kept.
func (s *SQLiteStore) PurgeOriginals(ctx context.Context, cutoff time.Time) ([]string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	originals, err := database.Collect[uint64](ctx, tx, `
		SELECT DISTINCT o.id FROM media o
		JOIN media b ON b.source_id = o.id
		WHERE o.created_at < ? AND NOT EXISTS (SELECT 1 FROM users u WHERE u.photo_media_id = o.id)
		LIMIT 1000`, database.Time(cutoff))
	if err != nil || len(originals) == 0 {
		return nil, err
	}
	in, ids := database.In(originals)
	keys, err := database.Collect[string](ctx, tx,
		`SELECT file_key FROM media WHERE id IN `+in+` OR source_id IN `+in+``, append(ids, ids...)...)
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM media WHERE id IN `+in, ids...); err != nil {
		return nil, err
	}
	return keys, tx.Commit()
}

func (s *SQLiteStore) PurgeKarma(ctx context.Context) error {
	return karma.NewStore(s.db).Purge(ctx)
}

func (s *SQLiteStore) PurgeDevices(ctx context.Context, cutoff time.Time) error {
	return device.NewRepository(s.db).Purge(ctx, cutoff)
}

func (s *SQLiteStore) PurgeExpiredIPBans(ctx context.Context) (int64, error) {
	return database.Affected(s.db.ExecContext(ctx, `DELETE FROM ip_bans WHERE expires_at <= CURRENT_TIMESTAMP`))
}
