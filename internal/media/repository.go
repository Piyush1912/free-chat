package media

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/v3danth/free-chat/internal/database"
)

type Repository interface {
	Create(ctx context.Context, m Media) (Media, error)
	GetByID(ctx context.Context, id uint64) (Media, error)
	// GetShared is GetByID for an image opened through a message's ticket,
	// plus whether that message is hidden (removed by a moderator, or
	// taken down by reports). A message not saved yet is not hidden.
	GetShared(ctx context.Context, id, messageID uint64) (m Media, messageHidden bool, err error)
	// MarkRemoved soft-deletes the row and returns it as it was.
	MarkRemoved(ctx context.Context, id uint64) (Media, error)
	// ClearRemoved undoes MarkRemoved, for an image restored after a hide.
	ClearRemoved(ctx context.Context, id uint64) error
	BanHash(ctx context.Context, sha []byte, actorID uint64) error
	IsHashBanned(ctx context.Context, sha []byte) (bool, error)
	// ClaimView records viewer opening a view-once message's image; false
	// when they already had.
	ClaimView(ctx context.Context, messageID, viewer uint64) (bool, error)
}

type SQLiteRepository struct {
	db *sql.DB
	// stmts runs the fixed queries prepared; built-up SQL uses db.
	stmts *database.Stmts
}

func NewRepository(db *sql.DB) *SQLiteRepository {
	return &SQLiteRepository{db: db, stmts: database.NewStmts(db)}
}

func (r *SQLiteRepository) Create(ctx context.Context, m Media) (Media, error) {
	res, err := r.db.ExecContext(ctx, `
		INSERT INTO media (owner_id, source_id, file_key, sha256, width, height, bytes, duration_ms)
		VALUES (?, NULLIF(?, 0), ?, ?, ?, ?, ?, ?)`, m.OwnerID, m.SourceID, m.Key, m.SHA256, m.Width, m.Height, m.Bytes, m.DurationMS)
	if err != nil {
		return Media{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Media{}, err
	}
	return r.GetByID(ctx, uint64(id))
}

const mediaColumns = `id, owner_id, COALESCE(source_id, 0), file_key, sha256, width, height, bytes, duration_ms, removed_at, created_at`

func (r *SQLiteRepository) GetByID(ctx context.Context, id uint64) (Media, error) {
	var m Media
	err := scanMedia(r.stmts.QueryRowContext(ctx, `SELECT `+mediaColumns+` FROM media WHERE id = ?`, id), &m)
	return m, err
}

// GetShared reads the image and its message's state in one round trip.
func (r *SQLiteRepository) GetShared(ctx context.Context, id, messageID uint64) (Media, bool, error) {
	var (
		m      Media
		hidden bool
	)
	err := scanMedia(r.stmts.QueryRowContext(ctx, `
		SELECT `+mediaColumns+`,
			EXISTS (SELECT 1 FROM messages WHERE id = ? AND hidden_at IS NOT NULL)
		FROM media WHERE id = ?`, messageID, id), &m, &hidden)
	return m, hidden, err
}

// scanMedia reads mediaColumns, then any extra columns, from row into m.
func scanMedia(row *sql.Row, m *Media, extra ...any) error {
	var removed sql.NullTime
	dest := append([]any{&m.ID, &m.OwnerID, &m.SourceID, &m.Key, &m.SHA256, &m.Width, &m.Height, &m.Bytes, &m.DurationMS, &removed, &m.CreatedAt}, extra...)
	err := row.Scan(dest...)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("read media: %w", err)
	}
	m.RemovedAt = database.TimePtr(removed)
	return nil
}

func (r *SQLiteRepository) MarkRemoved(ctx context.Context, id uint64) (Media, error) {
	m, err := r.GetByID(ctx, id)
	if err != nil {
		return Media{}, err
	}
	_, err = r.db.ExecContext(ctx, `UPDATE media SET removed_at = CURRENT_TIMESTAMP WHERE id = ? AND removed_at IS NULL`, id)
	return m, err
}

func (r *SQLiteRepository) ClearRemoved(ctx context.Context, id uint64) error {
	_, err := r.db.ExecContext(ctx, `UPDATE media SET removed_at = NULL WHERE id = ?`, id)
	return err
}

func (r *SQLiteRepository) BanHash(ctx context.Context, sha []byte, actorID uint64) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT OR IGNORE INTO banned_media_hashes (sha256, created_by) VALUES (?, NULLIF(?, 0))`, sha, actorID)
	return err
}

func (r *SQLiteRepository) IsHashBanned(ctx context.Context, sha []byte) (bool, error) {
	var banned bool
	err := r.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM banned_media_hashes WHERE sha256 = ?)`, sha).Scan(&banned)
	return banned, err
}

// ClaimView relies on the primary key: of two racing opens, exactly one
// inserts the row.
func (r *SQLiteRepository) ClaimView(ctx context.Context, messageID, viewer uint64) (bool, error) {
	res, err := r.stmts.ExecContext(ctx, `INSERT OR IGNORE INTO message_views (message_id, viewer_id) VALUES (?, ?)`, messageID, viewer)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}
