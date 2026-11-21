package user

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/v3danth/free-chat/internal/apperr"
	"github.com/v3danth/free-chat/internal/database"
)

var (
	ErrNotFound      = apperr.New(apperr.NotFound, "user not found")
	ErrEmailTaken    = apperr.New(apperr.Conflict, "email already registered")
	ErrNameTaken     = apperr.New(apperr.Conflict, "that name belongs to a member")
	ErrPhotoNotYours = apperr.New(apperr.Forbidden, "you can only use a photo you uploaded")
)

const memberNameIndex = "uniq_member_name"

type Repository interface {
	// Create inserts u and returns the stored row, including DB defaults.
	Create(ctx context.Context, u User) (User, error)
	GetByID(ctx context.Context, id uint64) (User, error)
	GetByEmail(ctx context.Context, email string) (User, error)
	// UpdateCard changes the editable card fields; photoID must belong to
	// the user and not be removed, or ErrPhotoNotYours.
	UpdateCard(ctx context.Context, id uint64, tags []string, about, location string, photoID *uint64) error
	UpdateSettings(ctx context.Context, id uint64, s Settings) error
	// TouchMany marks every id seen now, in as few statements as it can.
	TouchMany(ctx context.Context, ids []uint64) error
	SetRole(ctx context.Context, id uint64, role Role) error
	// SetBan sets or clears a ban; banning also revokes every token.
	SetBan(ctx context.Context, id uint64, until *time.Time) error
	SetMute(ctx context.Context, id uint64, until *time.Time) error
	// RevokeTokens ends every session the user has (logout).
	RevokeTokens(ctx context.Context, id uint64) error
	// ListStaff returns every moderator and admin, admins first.
	ListStaff(ctx context.Context) ([]User, error)
	// RevokeGuestsNamed revokes the tokens of every guest called name
	// except keep.
	RevokeGuestsNamed(ctx context.Context, name string, keep uint64) error
	// IsGuestNameClaimedSince reports whether a guest newer than id is
	// called name.
	IsGuestNameClaimedSince(ctx context.Context, name string, id uint64) (bool, error)
	// AcceptTerms records that the user agreed to terms version now.
	AcceptTerms(ctx context.Context, id uint64, version string) error
}

type MySQLRepository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *MySQLRepository {
	return &MySQLRepository{db: db}
}

const selectUser = `
	SELECT u.id, u.kind, u.role, u.name, u.gender, u.age, u.tags, u.about, u.location,
	       u.aura, u.knocks_from, u.hide_gender, u.country_code, u.photo_media_id, m.file_key, u.email, u.password_hash,
	       u.token_version, u.banned_until, u.muted_until, u.ip_hash, u.terms_version, u.last_seen_at, u.created_at
	FROM users u
	LEFT JOIN media m ON m.id = u.photo_media_id AND m.removed_at IS NULL `

func (r *MySQLRepository) Create(ctx context.Context, u User) (User, error) {
	const query = `
		INSERT INTO users (kind, role, name, gender, age, tags, about, location,
		                   country_code, email, password_hash, ip_hash, terms_version, terms_accepted_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, IF(? IS NULL, NULL, CURRENT_TIMESTAMP))`

	p := u.Profile
	terms := nullString(u.TermsVersion)
	res, err := r.db.ExecContext(ctx, query, u.Kind, u.Role, p.Name, p.Gender, p.Age, tagsJSON(p.Tags),
		p.About, p.Location, nullString(u.Country), u.Email, u.PasswordHash, u.IPHash, terms, terms)
	switch {
	case database.IsDuplicateKeyOn(err, memberNameIndex):
		return User{}, ErrNameTaken
	case database.IsDuplicateKey(err):
		return User{}, ErrEmailTaken
	case err != nil:
		return User{}, err
	}

	id, err := res.LastInsertId()
	if err != nil {
		return User{}, err
	}
	return r.GetByID(ctx, uint64(id))
}

func (r *MySQLRepository) GetByID(ctx context.Context, id uint64) (User, error) {
	return r.one(ctx, selectUser+`WHERE u.id = ?`, id)
}

func (r *MySQLRepository) GetByEmail(ctx context.Context, email string) (User, error) {
	return r.one(ctx, selectUser+`WHERE u.email = ?`, email)
}

func (r *MySQLRepository) UpdateCard(ctx context.Context, id uint64, tags []string, about, location string, photoID *uint64) error {
	const query = `
		UPDATE users SET tags = ?, about = ?, location = ?, photo_media_id = ?
		WHERE id = ? AND (? IS NULL OR EXISTS (
			SELECT 1 FROM media WHERE id = ? AND owner_id = ? AND removed_at IS NULL))`

	res, err := r.db.ExecContext(ctx, query, tagsJSON(tags), about, location, photoID, id, photoID, photoID, id)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		if photoID != nil {
			return ErrPhotoNotYours
		}
		return ErrNotFound
	}
	return nil
}

func (r *MySQLRepository) UpdateSettings(ctx context.Context, id uint64, s Settings) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE users SET aura = ?, knocks_from = ?, hide_gender = ? WHERE id = ?`,
		nullString(s.Aura), s.KnocksFrom, s.HideGender, id)
	return err
}

// touchChunk bounds one TouchMany statement's IN list.
const touchChunk = 500

func (r *MySQLRepository) TouchMany(ctx context.Context, ids []uint64) error {
	var q strings.Builder
	args := make([]any, 0, min(len(ids), touchChunk))
	for start := 0; start < len(ids); start += touchChunk {
		chunk := ids[start:min(start+touchChunk, len(ids))]
		q.Reset()
		q.Grow(64 + 2*len(chunk))
		q.WriteString(`UPDATE users SET last_seen_at = NOW() WHERE id IN (`)
		args = args[:0]
		for i, id := range chunk {
			if i > 0 {
				q.WriteByte(',')
			}
			q.WriteByte('?')
			args = append(args, id)
		}
		q.WriteByte(')')
		if _, err := r.db.ExecContext(ctx, q.String(), args...); err != nil {
			return fmt.Errorf("touch %d users: %w", len(chunk), err)
		}
	}
	return nil
}

func (r *MySQLRepository) SetRole(ctx context.Context, id uint64, role Role) error {
	return r.exec(ctx, `UPDATE users SET role = ? WHERE id = ? AND kind = 'member'`, role, id)
}

func (r *MySQLRepository) SetBan(ctx context.Context, id uint64, until *time.Time) error {
	return r.exec(ctx, `
		UPDATE users SET banned_until = ?,
		       token_version = token_version + IF(? IS NULL, 0, 1)
		WHERE id = ?`, until, until, id)
}

// RevokeGuestsNamed hands a guest name to whoever claims it after its owner
// left: the old owner's token stops working, so two people never answer to
// one name. Names match ignoring case and accents (sameName), the rule
// NameKey applies in memory.
func (r *MySQLRepository) RevokeGuestsNamed(ctx context.Context, name string, keep uint64) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE users SET token_version = token_version + 1
		WHERE kind = 'guest' AND `+sameName+` AND id <> ?`, name, keep)
	return err
}

// sameName compares the name column with an argument under the one rule
// for names: case and accents ignored. It names the collation instead of
// trusting the column's, so the rule cannot drift from NameKey if the
// table changes. The idx_guest_name index is still used.
const sameName = "name = ? COLLATE utf8mb4_0900_ai_ci"

// IsGuestNameClaimedSince tells a returning guest why their session ended.
// Ids only grow, so a newer guest with the name is the one who took it.
func (r *MySQLRepository) IsGuestNameClaimedSince(ctx context.Context, name string, id uint64) (bool, error) {
	var claimed bool
	err := r.db.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM users WHERE kind = 'guest' AND `+sameName+` AND id > ?)`,
		name, id).Scan(&claimed)
	return claimed, err
}

func (r *MySQLRepository) SetMute(ctx context.Context, id uint64, until *time.Time) error {
	return r.exec(ctx, `UPDATE users SET muted_until = ? WHERE id = ?`, until, id)
}

func (r *MySQLRepository) RevokeTokens(ctx context.Context, id uint64) error {
	return r.exec(ctx, `UPDATE users SET token_version = token_version + 1 WHERE id = ?`, id)
}

func (r *MySQLRepository) ListStaff(ctx context.Context) ([]User, error) {
	rows, err := r.db.QueryContext(ctx, selectUser+`WHERE u.role IN ('admin', 'moderator') ORDER BY u.role = 'admin' DESC, u.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var staff []User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		staff = append(staff, u)
	}
	return staff, rows.Err()
}

func (r *MySQLRepository) exec(ctx context.Context, query string, args ...any) error {
	res, err := r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *MySQLRepository) AcceptTerms(ctx context.Context, id uint64, version string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE users SET terms_version = ?, terms_accepted_at = CURRENT_TIMESTAMP WHERE id = ?`, version, id)
	return err
}

func (r *MySQLRepository) one(ctx context.Context, query string, args ...any) (User, error) {
	u, err := scanUser(r.db.QueryRowContext(ctx, query, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return u, err
}

func scanUser(row interface{ Scan(...any) error }) (User, error) {
	var (
		u             User
		country       sql.NullString
		aura          sql.NullString
		terms         sql.NullString
		banned, muted sql.NullTime
		tags          []byte
	)
	err := row.Scan(
		&u.ID, &u.Kind, &u.Role, &u.Profile.Name, &u.Profile.Gender, &u.Profile.Age,
		&tags, &u.Profile.About, &u.Profile.Location, &aura, &u.Settings.KnocksFrom,
		&u.Settings.HideGender, &country, &u.PhotoID,
		&u.PhotoKey, &u.Email, &u.PasswordHash, &u.TokenVersion, &banned, &muted,
		&u.IPHash, &terms, &u.LastSeenAt, &u.CreatedAt,
	)
	if err == nil {
		err = json.Unmarshal(tags, &u.Profile.Tags)
	}
	u.Country = country.String
	u.Settings.Aura = aura.String
	u.TermsVersion = terms.String
	u.BannedUntil = database.TimePtr(banned)
	u.MutedUntil = database.TimePtr(muted)
	return u, err
}

// tagsJSON stores tags as a JSON array; never null, so reads always decode.
func tagsJSON(tags []string) string {
	if tags == nil {
		tags = []string{}
	}
	data, _ := json.Marshal(tags) // a []string always marshals
	return string(data)
}

func nullString(s string) any {
	if s == "" {
		return nil
	}
	return s
}
